package auth

// StartSession exposes startSession, which only Login calls, to the session tests.
var StartSession = (*Service).startSession
