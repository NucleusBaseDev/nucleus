const TOKENS = 'Use a token from src/ui/tokens.css; literal colors live only there.'
const RAW_UNITS = ['px', 'rem', 'pt', 'pc', 'in', 'cm', 'mm', 'q']

// An inset part may take its parent's corner minus the inset.
const INSET = 'calc\\(var\\(--round-(control|card|panel)\\) - var\\(--space-\\d+\\)\\)'

/** The text sizes, weights and corners of DESIGN.md. `more` names the tokens one file has of its own. */
function approved({ sizes = '', weights = '', corners = '' } = {}) {
  const corner = `(0|inherit|var\\(--round-(mark|control|card|panel|full${corners})\\)|${INSET})`
  return [
    {
      'font-size': ['inherit', `/^var\\(--text-(title|title-small|heading|prose|row|ui|meta|tag${sizes})\\)$/`],
      'font-weight': ['inherit', `/^var\\(--weight-(text|ui|strong|title${weights})\\)$/`],
      '/^border(-.+)?-radius$/': [`/^${corner}( ${corner})*$/`],
      font: ['inherit'],
    },
    { message: 'Use one of the text sizes, weights and corners in src/ui/tokens.css (DESIGN.md, Typography and Shapes).' },
  ]
}

const [properties, options] = approved()

export default {
  rules: {
    'color-no-hex': [true, { message: TOKENS }],
    'color-named': ['never', { message: TOKENS }],
    'function-disallowed-list': [
      ['rgb', 'rgba', 'hsl', 'hsla', 'hwb', 'lab', 'lch', 'oklab', 'oklch', 'color', 'color-mix'],
      { message: TOKENS },
    ],
    'declaration-property-unit-disallowed-list': [
      {
        '/^(margin|padding|scroll-margin|scroll-padding)(-|$)/': RAW_UNITS,
        '/^(grid-)?(row-|column-)?gap$/': RAW_UNITS,
      },
      { message: 'Use a token from src/ui/tokens.css; spacing lives only there. 0, auto, %, em and viewport units are fine.' },
    ],
    'declaration-property-value-allowed-list': [properties, options],
    // The tests of the buttons and the class names read a rule as one block.
    'selector-nested-pattern': ['^(?!)', { message: 'Write the rule out: no nested rules.' }],
    'property-disallowed-list': [['/^--(text|weight|round)-/'], { message: 'The text sizes, weights and corners are set only in src/ui/tokens.css.' }],
  },
  overrides: [
    {
      files: ['src/ui/tokens.css'],
      rules: {
        'color-no-hex': null,
        'color-named': null,
        'function-disallowed-list': null,
        'declaration-property-unit-disallowed-list': null,
        'declaration-property-value-allowed-list': null,
        'property-disallowed-list': null,
      },
    },
    {
      // No buttons or classes in it: its groups of page states are nested.
      files: ['src/ui/base.css'],
      rules: { 'selector-nested-pattern': null },
    },
    {
      // The three levels of a heading in text, each a share of the heading size.
      files: ['src/editor/prose.css'],
      rules: {
        'declaration-property-value-allowed-list': [
          { ...properties, 'font-size': [...properties['font-size'], '/^calc\\(var\\(--text-heading\\) \\* [\\d.]+\\)$/'] },
          options,
        ],
      },
    },
    {
      files: ['src/features/auth/Login.module.css', 'src/features/auth/Wizard.module.css'],
      rules: { 'declaration-property-value-allowed-list': approved({ sizes: '|login-[a-z-]+', weights: '|login-[a-z]+', corners: '|login' }) },
    },
    {
      files: ['src/features/today/TodayScreen.module.css'],
      rules: { 'declaration-property-value-allowed-list': approved({ sizes: '|watermark-(fit|phone)', weights: '|watermark' }) },
    },
  ],
}
