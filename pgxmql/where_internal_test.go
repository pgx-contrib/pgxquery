package pgxmql

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("shiftPlaceholders", func() {
	It("returns input unchanged when delta is zero", func() {
		Expect(shiftPlaceholders("a = $1", 0)).To(Equal("a = $1"))
	})

	It("shifts active placeholders while skipping quotes, identifiers, and comments", func() {
		in := `a = $1 AND note = 'it''s $1' AND "col""$1" = $2 -- ignore $1
AND b = $3 /* outer /* nested $1 */ */ AND raw = $foo AND bad = $0 AND huge = $99999999999999999999999`
		got := shiftPlaceholders(in, 4)
		Expect(got).To(ContainSubstring("a = $5"))
		Expect(got).To(ContainSubstring("note = 'it''s $1'"))
		Expect(got).To(ContainSubstring(`"col""$1" = $6`))
		Expect(got).To(ContainSubstring("-- ignore $1"))
		Expect(got).To(ContainSubstring("AND b = $7"))
		Expect(got).To(ContainSubstring("/* outer /* nested $1 */ */"))
		Expect(got).To(ContainSubstring("AND raw = $foo"))
		Expect(got).To(ContainSubstring("AND bad = $0"))
		Expect(got).To(ContainSubstring("AND huge = $99999999999999999999999"))
	})

	It("handles unterminated quotes, identifiers, and line comments at EOF", func() {
		Expect(shiftPlaceholders("x = $1 AND s = 'open $1", 2)).To(Equal("x = $3 AND s = 'open $1"))
		Expect(shiftPlaceholders(`x = $1 AND "open $1`, 2)).To(Equal(`x = $3 AND "open $1`))
		Expect(shiftPlaceholders("x = $1 -- eof $1", 2)).To(Equal("x = $3 -- eof $1"))
	})
})
