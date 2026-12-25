// Package opener decides the Cross-Origin-Opener-Policy header (ADR-0020). It is a package of its own because an e2e build can
// leave the header out for the tests in WebKit (ADR-0023), and only the files of that build may know how (#134).
package opener
