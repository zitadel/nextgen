package view

import "regexp"

// styleClose is every way a CSS body can end the element that holds it. The
// HTML tokenizer closes a style element at the first case-insensitive
// "</style", whatever CSS syntax says the text means.
var styleClose = regexp.MustCompile(`(?i)</style`)

// safeCSS keeps css inside the style element Page writes it into, so a host
// that inlines a stylesheet it did not author — tenant branding, app config —
// cannot have markup injected into its login page. A stylesheet that holds no
// closing sequence is returned byte for byte.
//
// The sequence is replaced rather than dropped: dropping it would join the
// text on either side into a closing sequence this single pass no longer
// looks at, so "</sty</stylele>" would come out as "</style>".
func safeCSS(css string) string {
	return styleClose.ReplaceAllString(css, `<\/style`)
}
