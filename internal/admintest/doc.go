// Package admintest holds the fixtures admin's two test packages share: the
// probe-hook tests beside admin's export_test.go and the black-box tests in
// admin/test. It scripts an admin service over the sqltest driver with a
// blocking-lock dialect.
//
// The package exports:
//
//   - [Migrations], the two-migration set, one transactional and one not
//   - [Exists], [History], [Applied], and [Clean], scripted reads of the
//     history table's existence and rows
//   - [Dialect], a sqltest dialect with a blocking lock and a server version
//   - [Registry], a statement registry over fixed entries
//   - [Started], which starts a database over a scripted pool
//   - [New] and [NewService], which build an admin service on a scripted pool
package admintest
