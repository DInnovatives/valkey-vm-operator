package spec

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func newCluster(shards, replicas int, multi bool) ValkeyCluster {
	return ValkeyCluster{
		Metadata: Metadata{Name: "carts"},
		Spec:     ValkeyClusterSpec{Shards: WholeNumber(shards), ReplicasPerShard: WholeNumber(replicas), EC2: EC2{MultiZone: &multi}},
	}
}

func TestNodes(t *testing.T) {
	for _, c := range []struct {
		replicas int
		multi    bool
		want     string // name@zone
	}{
		{1, true, "carts-0-0@0 carts-0-1@1 carts-1-0@1 carts-1-1@2 carts-2-0@2 carts-2-1@0"},
		{2, true, "carts-0-0@0 carts-0-1@1 carts-0-2@2 carts-1-0@1 carts-1-1@2 carts-1-2@0 carts-2-0@2 carts-2-1@0 carts-2-2@1"},
		{1, false, "carts-0-0@0 carts-0-1@0 carts-1-0@0 carts-1-1@0 carts-2-0@0 carts-2-1@0"},
	} {
		var got []string
		for _, n := range newCluster(3, c.replicas, c.multi).Nodes() {
			got = append(got, fmt.Sprintf("%s@%d", n.Name, n.Zone))
			if n.Name != fmt.Sprintf("carts-%d-%d", n.ShardIndex, n.NodeIndex) {
				t.Errorf("the numbers do not fit the name: %+v", n)
			}
		}
		if got := strings.Join(got, " "); got != c.want {
			t.Errorf("%d replicas, multiZone %v: %s, want %s", c.replicas, c.multi, got, c.want)
		}
	}
}

// refusedShards lists the numbers of shards that a rule refuses.
func refusedShards(rule func(map[int]int) error) (refused []int) {
	for shards := 1; shards <= 16; shards++ {
		if rule(countPrimariesPerZone(newCluster(shards, 2, true).Nodes())) != nil {
			refused = append(refused, shards)
		}
	}
	return refused
}

// The first half of the zone rule: no zone holds half or more of the primaries.
func TestValidateZoneSpread(t *testing.T) {
	want := []int{1, 2, 4}
	if got := refusedShards(validateZoneSpread); !slices.Equal(got, want) {
		t.Errorf("refused: %v, want %v", got, want)
	}

	// Twin: a rule that refuses only more than half must let 4 shards pass.
	twin := func(zones map[int]int) error {
		total, most := 0, 0
		for _, n := range zones {
			total, most = total+n, max(most, n)
		}
		if 2*most > total {
			return fmt.Errorf("refused")
		}
		return nil
	}
	if got := refusedShards(twin); slices.Equal(got, want) || slices.Contains(got, 4) {
		t.Errorf("the twin was not caught: %v", got)
	}
}

// sharedZones lists the replicas that stand in the zone of their primary.
func sharedZones(nodes []ValkeyNode) (shared []string) {
	home := map[int]int{}
	for _, n := range nodes {
		if n.NodeIndex == 0 {
			home[n.ShardIndex] = n.Zone
		} else if n.Zone == home[n.ShardIndex] {
			shared = append(shared, n.Name)
		}
	}
	return shared
}

// The second half of the zone rule: every shard keeps a copy outside any one zone.
func TestNoReplicaInThePrimarysZone(t *testing.T) {
	for replicas := 1; replicas <= 2; replicas++ {
		for shards := 3; shards <= 16; shards++ {
			nodes := newCluster(shards, replicas, true).Nodes()
			if got := sharedZones(nodes); got != nil {
				t.Errorf("%d x %d: %v", shards, replicas, got)
			}

			// Twin: the first replica is moved into the zone of its primary.
			nodes[1].Zone = nodes[0].Zone
			if sharedZones(nodes) == nil {
				t.Errorf("%d x %d: the twin was not caught", shards, replicas)
			}
		}
	}
}
