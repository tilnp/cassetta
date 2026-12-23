package stats

import "time"

func day(t time.Time) int { return t.Local().Day() }

func zone() string { return time.Now().Location().String() }

func odd(t time.Time) int { return (t.Local)().Day() }
