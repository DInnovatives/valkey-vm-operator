package spec

import (
	"os"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func exampleFile(t *testing.T) string {
	t.Helper()
	text, err := os.ReadFile("../../examples/ec2.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// Each row changes one thing in the example file. An empty want means that the
// file is still good; else the error is about that, and about nothing else.
func TestLoad(t *testing.T) {
	good := exampleFile(t)
	const subnets, timeout = "[subnet-0aaa]", `timeout: "300"`
	for _, c := range []struct{ old, new, want string }{
		{"shards: 3", "shards: 3", ""},
		{"valkey-vm/v1alpha1", "valkey.io/v1alpha1", "apiVersion: must be valkey-vm/v1alpha1"},
		{"kind: ValkeyCluster", "kind: Cluster", "kind: "},
		{"name: carts", "name: Carts", "metadata.name: "},
		{"name: carts", "name: carts-", "metadata.name: "},
		{"name: carts", "name: loop", "metadata.name: "},
		{"{team: payments}", "{Name: x}", "metadata.labels[Name]: "},
		{"{team: payments}", `{"AWS:x": x}`, "metadata.labels[AWS:x]: "},
		{"{team: payments}", `{team: "x\ny"}`, "metadata.labels[team]: must be on one line"},
		{"{team: payments}", "{team: " + strings.Repeat("x", 257) + "}", "metadata.labels[team]: the number of characters must be at most 256"},

		{"shards: 3", "shards: 2", "spec.shards: must be at least 3"},
		{"shards: 3", "shards: 16", ""},
		{"shards: 3", "shards: 17", "spec.shards: must be at most 16"},
		{"shards: 3", "# shards: 3", "spec.shards: must be at least 3"},
		{"shards: 3", "shards: 3\n  shards: 4", "already defined"},
		{"shards: 3", "shards: 3\n  persistence: {size: 50Gi}", "field persistence not found"},
		{"replicasPerShard: 1", "# replicasPerShard: 1", "spec.replicasPerShard: must be at least 1"},
		{"replicasPerShard: 1", "replicasPerShard: 5", ""},
		{"replicasPerShard: 1", "replicasPerShard: 6", "spec.replicasPerShard: must be at most 5"},
		{`"9.2.2"`, `"8.1.0"`, ""},
		{`"9.2.2"`, `"9.3.0"`, "spec.version: "},
		{`"9.2.2"`, `"9.2"`, "spec.version: "},
		{"maxmemoryPercent: 60", "maxmemoryPercent: 0", "spec.maxmemoryPercent: must be at least 10"},
		{"maxmemoryPercent: 60", "maxmemoryPercent: 81", "spec.maxmemoryPercent: must be at most 80"},

		{timeout, "timeout: 300", ""},
		{timeout, "a-setting-of-tomorrow: x", ""},
		{timeout, `timeout: "300\nport 1"`, "spec.config[timeout]: must be on one line"},
		{timeout, `port: "1"`, "spec.config[port]: can't be set"},
		{timeout, `Port: "1"`, "spec.config[Port]: must be the name of a setting"},
		{timeout, `"port ": "1"`, "spec.config[port ]: must be the name of a setting"},
		{timeout, `"a\nb": x`, "spec.config[a?b]: must be the name of a setting"},
		{timeout, "tls-port: 1", "spec.config[tls-port]: can't be set"},
		{timeout, "cluster-announce-ip: x", "spec.config[cluster-announce-ip]: can't be set"},
		{timeout, "maxmemory: 1gb", "use spec.maxmemoryPercent"},
		{timeout, "maxclients: 0", "spec.config[maxclients]: "},
		{"maxmemory-policy: volatile-lru", "maxmemory-policy: lru", "spec.config[maxmemory-policy]: "},
		{`full-coverage: "no"`, `full-coverage: "false"`, "spec.config[cluster-require-full-coverage]: "},
		{`to-write: "0"`, `to-write: "1"`, ""},
		{`to-write: "0"`, `to-write: "2"`, "spec.config[min-replicas-to-write]: must be 0 to 1"},
		{`to-write: "0"`, `to-write: "01"`, "spec.config[min-replicas-to-write]: must be 0 to 1"},

		{"region: ap-south-1", "# region:", "spec.ec2.region: is missing"},
		{"region: ap-south-1", "region: us-east-1", "spec.ec2.imageRepository: must be in the region"},
		{"region: ap-south-1", "region: ap-south-1.amazonaws", "spec.ec2.imageRepository: must be in the region"},
		{"amazonaws.com/valkey ", "amazonaws.com/valkey:9.2.2 ", "spec.ec2.imageRepository: "},
		{"ami: ami-0123456789abcdef0", "ami: ami-", "spec.ec2.ami: "},
		{"[sg-0data]", "[]", "spec.ec2.securityGroups: the number of entries must be at least 1"},
		{"[sg-0data]", "[default]", "spec.ec2.securityGroups[0]: "},
		{"multiZone: false ", "# multiZone:", "spec.ec2.multiZone: is missing"},
		{"multiZone: false ", "multiZone: true ", "spec.ec2.subnets: must be three subnets"},
		{subnets, "[subnet-a, subnet-b]", "spec.ec2.subnets: must be one subnet"},
		{subnets, "[subnet-a, subnet-a]", "spec.ec2.subnets: must not hold the same entry twice"},
		{"instanceProfile:", "instanceProfile: x\n---\na:", "more than one YAML document"},
	} {
		if strings.Count(good, c.old) != 1 {
			t.Fatalf("%q is in the example %d times", c.old, strings.Count(good, c.old))
		}
		_, err := Load([]byte(strings.Replace(good, c.old, c.new, 1)))
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", c.new, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "\n")):
			t.Errorf("%s: %v, want only %q", c.new, err, c.want)
		}
	}
	if _, err := Load(nil); err == nil {
		t.Error("an empty file was taken")
	}
}

func TestLoadFillsDefaults(t *testing.T) {
	text := exampleFile(t)
	from, to := strings.Index(text, "  maxmemoryPercent:"), strings.Index(text, "  ec2:")
	g, err := Load([]byte(text[:from] + text[to:]))
	if err != nil {
		t.Fatal(err)
	}
	c := g.Spec.Config
	if g.Spec.MaxmemoryPercent != 60 || c["min-replicas-to-write"] != "0" || c["cluster-require-full-coverage"] != "no" || c["maxmemory-policy"] != "volatile-lru" {
		t.Errorf("%+v", g.Spec)
	}
}

// With three zones some rules are stricter.
func TestLoadMultiZone(t *testing.T) {
	text := strings.NewReplacer("multiZone: false", "multiZone: true", "[subnet-0aaa]", "[subnet-a, subnet-b, subnet-c]").Replace(exampleFile(t))
	for _, c := range []struct{ old, new, want string }{
		{"shards: 3", "shards: 3", ""},
		{"shards: 3", "shards: 4", "spec.shards: must be 3, or 5 to 16"},
		{"shards: 3", "shards: 5", ""},
		{"replicasPerShard: 1", "replicasPerShard: 2", ""},
		{"replicasPerShard: 1", "replicasPerShard: 3", "spec.replicasPerShard: must be at most 2"},
	} {
		_, err := Load([]byte(strings.Replace(text, c.old, c.new, 1)))
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.new, err, c.want)
		}
	}
}

func TestMostMachines(t *testing.T) {
	for shards, want := range map[string]bool{"12": true, "13": false} { // 4 machines each, 48 at most
		text := strings.NewReplacer("shards: 3", "shards: "+shards, "replicasPerShard: 1", "replicasPerShard: 3").Replace(exampleFile(t))
		if _, err := Load([]byte(text)); (err == nil) != want {
			t.Errorf("%s shards: %v", shards, err)
		}
	}
}

// misreadNumbers lists the texts that are read as a number, though they are not
// one in plain digits.
func misreadNumbers(read func(string) error) (misread []string) {
	for _, text := range []string{"2.5", "2.0", "010", "0x10", "0b10", "1_0", "+2", "2e0", `"2"`, "two", "[2]"} {
		if read("n: "+text) == nil {
			misread = append(misread, text)
		}
	}
	return misread
}

func TestWholeNumber(t *testing.T) {
	read := func(text string) error { return yaml.Unmarshal([]byte(text), &struct{ N WholeNumber }{}) }
	if got := misreadNumbers(read); got != nil {
		t.Errorf("taken: %q", got)
	}
	// Twin: a plain int in its place must take some of them.
	twin := func(text string) error { return yaml.Unmarshal([]byte(text), &struct{ N int }{}) }
	if misreadNumbers(twin) == nil {
		t.Error("the twin was not caught")
	}
}
