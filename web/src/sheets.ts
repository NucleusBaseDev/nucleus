// The global style sheets: the tokens, what belongs to the page, and the
// document in the editor, whose elements the schemas write. Everything else is
// in a CSS Module beside its component. No module may depend on where the build
// puts it: where two rules meet on one element, the winner is more specific.
import './ui/tokens.css'
import './ui/base.css'
import './editor/proseMirror.css'
import './editor/prose.css'
import './editor/codeHighlight.css'
import './editor/diffMarks.css'
