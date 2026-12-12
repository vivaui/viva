// Package style is the vocabulary a control's look is chosen with: variants and
// sizes, the resolved looks a recipe returns, and the values a painter reads
// (segment options, table columns, tooltip sides, and the like). It carries
// values only: behaviour, state machines and layout live in package base, whose
// recipes and painters both speak this vocabulary through package components.
//
// The direction is gfx -> style -> base -> ui, with components next to base
// above style. A type that changes state or measures with a canvas belongs in
// base, not here; if a value is only ever consumed by a painter, it belongs
// here.
package style

// Status is the outcome a control reports through color: the one vocabulary an
// alert, a tag and a field share, so a state is written the same way wherever it
// shows.
type Status uint8

const (
	// StatusDefault is no outcome: the neutral look. It is the zero value.
	StatusDefault Status = iota
	// StatusSuccess is something that went well.
	StatusSuccess
	// StatusWarning is something that needs attention but has not failed.
	StatusWarning
	// StatusDanger is something that failed or is wrong.
	StatusDanger
)

// Variant selects a control's look among the design system's variants.
type Variant uint8

const (
	// VariantDefault is the standard button: a neutral surface with a rim. It is
	// the zero value, matching the desktop convention that the plain push button
	// is what you get when you ask for nothing.
	VariantDefault Variant = iota
	// VariantPrimary is the emphasized action: the primary fill.
	VariantPrimary
	// VariantSecondary is a quiet fill.
	VariantSecondary
	// VariantDanger is for an action that cannot be undone.
	VariantDanger
	// VariantWarning is for an action that needs attention but has not failed.
	VariantWarning
	// VariantSuccess is for an action that confirms a good outcome.
	VariantSuccess
	// VariantInfo is for an informational action.
	VariantInfo
	// VariantGhost has no rim or fill at rest.
	VariantGhost
	// VariantLink looks like a link.
	VariantLink
)

// Size selects a control's height and padding.
type Size uint8

const (
	SizeDefault Size = iota
	SizeXSmall
	SizeSmall
	SizeLarge
	SizeIcon
	SizeIconXSmall
	SizeIconSmall
	SizeIconLarge
)

// ButtonVariant is Variant under the name a button's looks use.
type ButtonVariant = Variant
