package spec

import "fmt"

// ValkeyNode is one Valkey node of a cluster. It keeps its name when its machine
// is replaced. Names and numbers are those of valkey-operator.
type ValkeyNode struct {
	Name       string // "carts-1-0": cluster carts, shard 1, node 0
	ShardIndex int    // from 0
	NodeIndex  int    // from 0; a new cluster starts with node 0 as the primary of its shard
	Zone       int    // which of spec.ec2.subnets the node is in, from 0
}

// Nodes gives the nodes of a cluster that Load returned, always in the same
// order. A shard has one node more than it has replicas. In a multi-zone cluster
// the nodes of a shard stand in different zones, and the first primaries are
// spread over all three.
func (c ValkeyCluster) Nodes() []ValkeyNode {
	zones := 1
	if *c.Spec.EC2.MultiZone {
		zones = 3
	}
	var nodes []ValkeyNode
	for shard := range int(c.Spec.Shards) {
		for index := range int(c.Spec.ReplicasPerShard) + 1 {
			nodes = append(nodes, ValkeyNode{
				Name:       fmt.Sprintf("%s-%d-%d", c.Metadata.Name, shard, index),
				ShardIndex: shard,
				NodeIndex:  index,
				Zone:       (shard + index) % zones,
			})
		}
	}
	return nodes
}

// validateZoneSpread refuses a layout in which the loss of one zone takes half
// or more of the primaries, because the rest could then not vote.
func validateZoneSpread(primariesPerZone map[int]int) error {
	total, most := 0, 0
	for _, n := range primariesPerZone {
		total, most = total+n, max(most, n)
	}
	if 2*most >= total {
		return fmt.Errorf("one zone would hold %d of %d primaries; half or more is refused", most, total)
	}
	return nil
}

// countPrimariesPerZone counts the primaries of a new cluster in each zone.
func countPrimariesPerZone(nodes []ValkeyNode) map[int]int {
	count := map[int]int{}
	for _, n := range nodes {
		if n.NodeIndex == 0 {
			count[n.Zone]++
		}
	}
	return count
}
