// Package spec holds the cluster file: its fields, how it is read and the rules
// it must keep.
package spec

import (
	"fmt"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// ValkeyCluster is one cluster file. The rules of a field stand beside it, in
// the tag `validate`. Rules that need more than one field are in validate.go.
type ValkeyCluster struct {
	APIVersion string            `yaml:"apiVersion" validate:"eq=valkey-vm/v1alpha1"`
	Kind       string            `yaml:"kind" validate:"eq=ValkeyCluster"`
	Metadata   Metadata          `yaml:"metadata"`
	Spec       ValkeyClusterSpec `yaml:"spec"`
}

// Metadata names the cluster.
type Metadata struct {
	Name   string            `yaml:"name" validate:"cluster_name,ne=loop"`
	Labels map[string]string `yaml:"labels" validate:"max=20,dive,keys,label_name,endkeys,max=256,one_line"` // extra tags on every machine
}

// ValkeyClusterSpec is what the cluster must look like.
type ValkeyClusterSpec struct {
	Shards           WholeNumber       `yaml:"shards" validate:"min=3,max=16"`
	ReplicasPerShard WholeNumber       `yaml:"replicasPerShard" validate:"min=1,max=5"`
	Version          string            `yaml:"version" validate:"valkey_version"`
	MaxmemoryPercent WholeNumber       `yaml:"maxmemoryPercent" validate:"min=10,max=80"`
	Config           map[string]string `yaml:"config" validate:"dive,keys,config_key,not_maxmemory,not_reserved,endkeys,one_line"` // Valkey settings under Valkey's own names
	EC2              EC2               `yaml:"ec2"`
}

// EC2 says where the machines run. On each one Valkey runs in a Docker
// container. MultiZone is a pointer, so that a missing line can be told from
// false.
type EC2 struct {
	Region          string   `yaml:"region" validate:"required"`
	Env             string   `yaml:"env" validate:"env_name"`
	InstanceType    string   `yaml:"instanceType" validate:"required"`
	AMI             string   `yaml:"ami" validate:"ami_id"`
	ImageRepository string   `yaml:"imageRepository" validate:"ecr_repository"` // the user's ECR copy of the Valkey image
	MultiZone       *bool    `yaml:"multiZone" validate:"required"`
	Subnets         []string `yaml:"subnets" validate:"unique,dive,subnet_id"`
	SecurityGroups  []string `yaml:"securityGroups" validate:"min=1,dive,security_group_id"`
	InstanceProfile string   `yaml:"instanceProfile" validate:"required"`
}

// WholeNumber is a number in plain digits. Without this type the YAML library
// reads 3.5 as 3 and 010 as 8, and says nothing.
type WholeNumber int

// UnmarshalYAML refuses everything but plain digits.
func (w *WholeNumber) UnmarshalYAML(value *yaml.Node) error {
	n, err := strconv.Atoi(value.Value)
	if err != nil || strconv.Itoa(n) != value.Value || value.Style != 0 { // style 0: no quotes
		return &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: must be a whole number in plain digits, without quotes", value.Line)}}
	}
	*w = WholeNumber(n)
	return nil
}
