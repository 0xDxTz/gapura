package template

// CanSleep tells whether a node can put servers of this template to sleep: it
// must see how many players are on, and be able to answer in the game's place
// and notice that somebody wants to join.
func (t Template) CanSleep() bool { return t.Query != nil && t.Query.Type == "minecraft" }
