package live

import "image/color"

// Person is someone in a session, as their Google sign-in says.
type Person struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Avatar string `json:"avatar_url,omitempty"`
	Color  int    `json:"color"`           // which of Colors marks them
	State  string `json:"state,omitempty"` // invited, joining, here, left
	Host   bool   `json:"host,omitempty"`
}

// Colors mark each person's cursor and picture: easy to tell apart on
// light and dark pages.
var Colors = []color.NRGBA{
	{0x3b, 0x82, 0xf6, 0xff}, // blue
	{0xef, 0x44, 0x44, 0xff}, // red
	{0x10, 0xb9, 0x81, 0xff}, // green
	{0xf5, 0x9e, 0x0b, 0xff}, // amber
	{0xa8, 0x55, 0xf7, 0xff}, // purple
	{0xec, 0x48, 0x99, 0xff}, // pink
	{0x06, 0xb6, 0xd4, 0xff}, // cyan
	{0x84, 0xcc, 0x16, 0xff}, // lime
}

// ColorOf is p's colour.
func (p Person) ColorOf() color.NRGBA { return Colors[((p.Color%len(Colors))+len(Colors))%len(Colors)] }

// First is p's first name, or what there is.
func (p Person) First() string {
	for i, r := range p.Name {
		if r == ' ' && i > 0 {
			return p.Name[:i]
		}
	}
	if p.Name != "" {
		return p.Name
	}
	return p.Email
}
