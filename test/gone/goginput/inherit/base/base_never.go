//go:build never

package base

/*
	gog:"input: {
			never: {
				desktop: { BaseKeyEntity: { key: [ KeyEscape ] } }
			}
		}"
*/
func (s Screen) InputNever() {}
