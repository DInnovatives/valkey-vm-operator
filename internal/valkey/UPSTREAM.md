# Where this package comes from

This package started as a copy of `internal/valkey` in
[valkey-operator](https://github.com/valkey-io/valkey-operator), at commit
`54d74f7c6a3638229e1b024888c2a5cc0ddd8ac2` (10 Dec 2026). That project is
licensed under the Apache License 2.0.

The code is ours to change from here on. When you change a copied file, keep its
licence header and add a line below it that says the file was changed. The
licence asks for that.

Changed so far: `cluster_migration.go`, `clusterstate.go` and `pool.go` log
through `logr`, and not through the Kubernetes helper.

Left out: the test files that need testify, a mock library or the Kubernetes
logger.
