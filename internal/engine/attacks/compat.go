package attacks

import "fmt"

// EngineGaps lists the parts of an attack configuration that `engine` (e.g. registry.EngineCudaMtpm)
// does not implement bit for bit. Empty means comparable.
func EngineGaps(attackType string, tieBreak TieBreaker, engine string) []string {
	var gaps []string
	if info, err := AttackInfo(attackType); err != nil || !info.Meta.Supports(engine) {
		gaps = append(gaps, fmt.Sprintf("attack %s", attackType))
	}
	name := DefaultTieBreak
	if tieBreak != nil {
		name = tieBreak.Name()
	}
	if info, err := TieBreakInfo(name); err != nil || !info.Meta.Supports(engine) {
		gaps = append(gaps, fmt.Sprintf("tie-break %s", name))
	}
	return gaps
}
