package caaclient

// DefaultBaseURL is the Cover Art Archive (ADR-0022): the only place a release build gets covers from (ADR-0020).
const DefaultBaseURL = "https://coverartarchive.org"

// The hosts the archive redirects to: archive.org, then one of its storage hosts, whose names change
// (dn710609.ca.archive.org, ia600403.us.archive.org).
const archiveHost = "archive.org"
