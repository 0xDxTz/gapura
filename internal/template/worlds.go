package template

import "slices"

// TakesWorld tells whether a server can start with a world of Minecraft: Java
// Edition that somebody already has. Both keep the format of the game, and the
// panel checks for both which versions there are. Only for our own templates.
func (t Template) TakesWorld() bool {
	return slices.Contains([]string{"minecraft-paper", "minecraft-vanilla"}, t.ID)
}
