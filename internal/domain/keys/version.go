package keys

// Version is the key version (ADR-0010), stored as settings.key_version. Any change to the output of Fold, Track
// or Release bumps it and goes through the rebuild path (ADR-0028); TestGolden enforces this with a golden table
// per version.
const Version = 1
