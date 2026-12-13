package spec

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/go-playground/validator/v10"
)

const maxMachines = 48 // the largest cluster the design was sized for

// rule is a check of one text, and what to tell a person who breaks it.
type rule struct {
	matches func(string) bool
	want    string
}

// rules are our own names for use in the tag `validate`, beside those of the
// library (https://pkg.go.dev/github.com/go-playground/validator/v10).
var rules = map[string]rule{
	"cluster_name":      {matcher(`^[a-z]([a-z0-9-]{0,30}[a-z0-9])?$`), "must be 1 to 32 small letters, digits and `-`, with a letter first and no `-` at the end"},
	"label_name":        {isLabelName, "must be 1 to 128 letters, digits and + - = . , _ : @, and not a name that the tool or AWS keeps"},
	"one_line":          {isOneLine, "must be on one line"}, // in a setting, a line break would start a second one
	"valkey_version":    {matcher(`^(9\.[012]|8\.1)\.(0|[1-9][0-9]*)$`), `must be a 9.2, 9.1, 9.0 or 8.1 version, such as "9.2.2"`},
	"env_name":          {matcher(`^[a-z][a-z0-9]{0,15}$`), "must be 1 to 16 small letters and digits, with a letter first"},
	"ami_id":            {matcher(`^ami-[a-z0-9]+$`), "must be the ID of a machine image, such as ami-0123456789abcdef0"},
	"subnet_id":         {matcher(`^subnet-[a-z0-9]+$`), "must be the ID of a subnet, such as subnet-0123456789abcdef0"},
	"security_group_id": {matcher(`^sg-[a-z0-9]+$`), "must be the ID of a security group, such as sg-0123456789abcdef0"},
	"config_key":        {matcher(`^[a-z0-9][a-z0-9._-]*$`), "must be the name of a setting in small letters"}, // Valkey would take "Port" and "port " as port
	"not_maxmemory":     {func(s string) bool { return s != "maxmemory" }, "can't be set here: use spec.maxmemoryPercent"},
	"not_reserved":      {isFreeConfigKey, "can't be set: the tool sets it itself, or it would break a node"},
	"ecr_repository":    {matcher(`^[0-9]{12}\.dkr\.ecr\.[a-z0-9-]+\.amazonaws\.com/[a-z0-9]+([._/-][a-z0-9]+)*$`), "must be an ECR repository with no tag, such as 123456789012.dkr.ecr.ap-south-1.amazonaws.com/valkey"},
}

func matcher(pattern string) func(string) bool { return regexp.MustCompile(pattern).MatchString }

var hasLabelNameForm = matcher(`^[A-Za-z0-9+=.,_:@-]{1,128}$`)

func isLabelName(s string) bool {
	return hasLabelNameForm(s) && !slices.Contains([]string{"Name", ".", "..", "_index"}, s) &&
		!strings.HasPrefix(s, "valkey-vm-") && !strings.HasPrefix(strings.ToLower(s), "aws:")
}

func isOneLine(s string) bool { return !strings.ContainsFunc(s, unicode.IsControl) }

var fieldValidator = newFieldValidator()

func newFieldValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterTagNameFunc(func(f reflect.StructField) string { return f.Tag.Get("yaml") })
	for name, rule := range rules {
		matches := func(f validator.FieldLevel) bool { return rule.matches(f.Field().String()) }
		if err := v.RegisterValidation(name, matches); err != nil {
			panic(err) // only a bad name in the table above
		}
	}
	return v
}

// validateFields checks each field by itself. It returns one line for each rule
// that the cluster breaks.
func validateFields(c ValkeyCluster) (problems []string) {
	fieldErrs, _ := errors.AsType[validator.ValidationErrors](fieldValidator.Struct(c))
	for _, e := range fieldErrs {
		field := strings.TrimPrefix(e.Namespace(), "ValkeyCluster.")
		problems = append(problems, fmt.Sprintf("%s: %s", field, describeRule(e)))
	}
	for key, rule := range configValueRules {
		if value, isSet := c.Spec.Config[key]; isSet && !rule.matches(value) {
			problems = append(problems, fmt.Sprintf("spec.config[%s]: %s", key, rule.want))
		}
	}
	slices.Sort(problems) // Go gives the entries of a map in any order
	return problems
}

func describeRule(e validator.FieldError) string {
	counted := map[reflect.Kind]string{
		reflect.String: "the number of characters ",
		reflect.Map:    "the number of entries ",
		reflect.Slice:  "the number of entries ",
	}[e.Kind()]
	switch e.Tag() {
	case "required":
		return "is missing"
	case "eq":
		return "must be " + e.Param()
	case "ne":
		return "must not be " + e.Param()
	case "min":
		return counted + "must be at least " + e.Param()
	case "max":
		return counted + "must be at most " + e.Param()
	case "unique":
		return "must not hold the same entry twice"
	}
	return rules[e.Tag()].want
}

// validateTogether checks the rules that need more than one field.
func validateTogether(c ValkeyCluster) (problems []string) {
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	shards, replicas, ec2 := int(c.Spec.Shards), int(c.Spec.ReplicasPerShard), c.Spec.EC2

	if *ec2.MultiZone {
		if len(ec2.Subnets) != 3 {
			add("spec.ec2.subnets: must be three subnets in three different zones, because multiZone is true")
		}
		if replicas > 2 {
			add("spec.replicasPerShard: must be at most 2, because multiZone is true: each machine of a shard has its own zone")
		}
		if err := validateZoneSpread(countPrimariesPerZone(c.Nodes())); err != nil {
			add("spec.shards: must be 3, or 5 to 16, because multiZone is true: %v", err)
		}
	} else if len(ec2.Subnets) != 1 {
		add("spec.ec2.subnets: must be one subnet, because multiZone is false")
	}
	if n := shards * (replicas + 1); n > maxMachines {
		add("spec: %d shards with %d machines each are %d machines; a cluster has at most %d", shards, replicas+1, n, maxMachines)
	}
	if !strings.Contains(ec2.ImageRepository, ".ecr."+ec2.Region+".amazonaws.com/") {
		add("spec.ec2.imageRepository: must be in the region of the cluster, %s", ec2.Region)
	}
	// Compared as text: the number of replicas has one digit.
	if n := c.Spec.Config["min-replicas-to-write"]; len(n) != 1 || n < "0" || n > strconv.Itoa(replicas) {
		add("spec.config[min-replicas-to-write]: must be 0 to %d, the number of replicas; with more the cluster would never take a write", replicas)
	}
	return problems
}

// reservedConfigKeys are the settings that the tool sets itself, and those that
// would break a node. Old names that Valkey still takes are here too. All names
// that start with cluster-announce- or tls- are reserved as well.
var reservedConfigKeys = []string{
	"aclfile", "appendonly", "availability-zone", "bind",
	"cluster-allow-replica-migration", "cluster-config-file", "cluster-config-save-behavior", "cluster-enabled",
	"cluster-port", "cluster-preferred-endpoint-type", "cluster-replica-no-failover", "cluster-replica-validity-factor",
	"cluster-slave-no-failover", "cluster-slave-validity-factor",
	"daemonize", "dbfilename", "dir", "include", "loadmodule", "logfile",
	"masterauth", "masteruser", "maxmemory", "min-slaves-to-write", "pidfile", "port", "primaryauth", "primaryuser", "protected-mode",
	"rdb-del-sync-files", "rename-command", "replicaof", "requirepass", "save", "shutdown-on-sigterm", "slaveof", "supervised", "user",
}

func isFreeConfigKey(key string) bool {
	return !slices.Contains(reservedConfigKeys, key) && !strings.HasPrefix(key, "cluster-announce-") && !strings.HasPrefix(key, "tls-")
}

// configValueRules are the values we can judge. Valkey judges all others when
// it starts.
var configValueRules = map[string]rule{
	"cluster-require-full-coverage": {matcher(`^(yes|no)$`), "must be yes or no"},
	"maxclients":                    {matcher(`^[1-9][0-9]*$`), "must be a whole number from 1"},
	"maxmemory-policy":              {matcher(`^(noeviction|(allkeys|volatile)-(lru|lfu|random)|volatile-ttl)$`), "must be one of Valkey's policies, such as volatile-lru"},
}

// joinLines makes one error of the problems. A key of the file can hold a line
// break, which would look like one more problem, so it is taken out.
func joinLines(problems []string) error {
	for i, problem := range problems {
		problems[i] = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return '?'
			}
			return r
		}, problem)
	}
	return errors.New(strings.Join(problems, "\n"))
}
