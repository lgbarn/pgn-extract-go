package chess

// SevenTagRoster contains the seven required PGN tags in order.
var SevenTagRoster = []string{
	"Event",
	"Site",
	"Date",
	"Round",
	"White",
	"Black",
	"Result",
}

// sevenTagRosterSet provides O(1) lookup for seven tag roster membership.
var sevenTagRosterSet map[string]struct{}

func init() {
	sevenTagRosterSet = make(map[string]struct{}, len(SevenTagRoster))
	for _, tag := range SevenTagRoster {
		sevenTagRosterSet[tag] = struct{}{}
	}
}

// IsSevenTagRosterTag returns true if the tag is one of the seven required tags.
func IsSevenTagRosterTag(tag string) bool {
	_, ok := sevenTagRosterSet[tag]
	return ok
}
