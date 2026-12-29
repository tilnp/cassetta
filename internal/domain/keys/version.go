package keys

// Version is the key version (ADR-0010), stored as settings.key_version. Any change to the output of Fold, Track
// or Release bumps it, and the catalog has to be derived again (ADR-0010, ADR-0028); TestGolden enforces this with a golden table
// per version.
const Version = 1
