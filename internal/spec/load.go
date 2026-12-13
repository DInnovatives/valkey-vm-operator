package spec

import (
	"bytes"
	"errors"
	"io"
	"maps"

	"go.yaml.in/yaml/v3"
)

// Load reads a cluster file, fills in the defaults and checks every rule. The
// error has one line for each problem.
func Load(text []byte) (ValkeyCluster, error) {
	c := ValkeyCluster{Spec: ValkeyClusterSpec{MaxmemoryPercent: 60}}
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	decoder.KnownFields(true)
	if err := decoder.Decode(&c); errors.Is(err, io.EOF) {
		return ValkeyCluster{}, errors.New("the file is empty")
	} else if typeErr, ok := errors.AsType[*yaml.TypeError](err); ok {
		return ValkeyCluster{}, joinLines(typeErr.Errors)
	} else if err != nil {
		return ValkeyCluster{}, err
	}
	if err := decoder.Decode(new(yaml.Node)); !errors.Is(err, io.EOF) {
		return ValkeyCluster{}, errors.New("the file holds more than one YAML document: one cluster per file")
	}

	// The defaults suit a cache: it goes on serving when a part of it is down.
	config := map[string]string{
		"min-replicas-to-write":         "0",
		"cluster-require-full-coverage": "no",
		"maxmemory-policy":              "volatile-lru",
	}
	maps.Copy(config, c.Spec.Config) // what the file says wins
	c.Spec.Config = config

	problems := validateFields(c)
	if len(problems) == 0 { // the rules over more than one field need good fields
		problems = validateTogether(c)
	}
	if len(problems) > 0 {
		return ValkeyCluster{}, joinLines(problems)
	}
	return c, nil
}
