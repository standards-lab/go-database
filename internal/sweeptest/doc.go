// Package sweeptest holds the fixtures sweep's two test packages share: the
// clock-hook tests beside sweep's export_test.go and the black-box tests in
// sweep/test. It builds a sweeper over the sqltest driver and scripts its
// reclaimers.
//
// The package exports:
//
//   - [Reclaimer], a reclaimer whose passes follow a script of [Result]s
//   - [Reports], which records the passes a sweeper reports
//   - [Logs], which captures what a sweeper logs
//   - [Waiting], a gate that signals when a pass begins to wait on it
//   - [Fixture], [NewFixture], and [Reg], which build a sweeper on a
//     scripted pool
//   - [Flag] and [Claimed], the responses to a lock's claim and release
//   - [Try] and [Unlock], the lock calls [WantLocks] checks
//   - [Await] and [Shutdown], which bound a wait and a drain
package sweeptest
