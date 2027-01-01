import { useId, useMemo, useRef, useState, type ReactNode } from 'react'
import { NucleusEditor, type NucleusEditorProps } from '../../../editor/Editor'
import { docToEditor } from '../../../editor/mapping'
import { SCHEMA_VERSION, type Doc, type DocNode } from '../../../editor/schema/model'
import { CriteriaMeter } from '../../../ui/CriteriaMeter'
import { ChevronRightIcon } from '../../../ui/icons'
import { useIsPhone } from '../../../ui/useIsPhone'
import { arrange, countCriteria, folds, missingWords, type Fold } from './sections'
import styles from './CheckDescription.module.css'

type EditorProps = Pick<NucleusEditorProps, 'links' | 'files' | 'allowHTMLPreview' | 'tickable'>

/**
 * A description as the check screen reads it: Outcome and Acceptance criteria in
 * a panel, then the rest in its own order, on the phone folded by section. Each
 * part is a read-only editor of its own, so what is read, tabbed to and heard
 * has one order. What is stored keeps the order it was written in: a tick goes
 * back to its own block (`onTick`). `version` changes when the description does.
 */
export function CheckDescription({ version, ...props }: EditorProps & {
  version: number
  description: Doc
  /** Called with a reader for the whole description, in its own order, after a box was ticked. */
  onTick: (read: () => Doc) => void
}) {
  // By title: an agent that rewrites the description gives its headings new ids.
  const [open, setOpen] = useState<string[]>([])
  const toggle = (title: string) => setOpen((all) => (all.includes(title) ? all.filter((t) => t !== title) : [...all, title]))
  return <Parts key={version} {...props} open={open} onToggle={toggle} />
}

function Parts({ description, onTick, open, onToggle, ...editor }: EditorProps & {
  description: Doc
  onTick: (read: () => Doc) => void
  open: string[]
  onToggle: (title: string) => void
}) {
  const phone = useIsPhone()
  const [blocks, setBlocks] = useState(() => docToEditor(description).content as DocNode[])
  const latest = useRef(blocks)
  const parts = useMemo(() => arrange(blocks), [blocks])
  const sections = useMemo(() => folds(parts.rest), [parts])
  const missing = missingWords(parts)

  const tick = (read: () => Doc) => {
    const changed = new Map(read().content.map((n) => [n.attrs?.id, n]))
    const next = latest.current.map((n) => changed.get(n.attrs?.id) ?? n)
    latest.current = next
    setBlocks(next)
    onTick(() => ({ schemaVersion: SCHEMA_VERSION, content: next }))
  }
  const textOf = (content: DocNode[], label: string) =>
    content.length > 0 && <NucleusEditor {...editor} initial={{ schemaVersion: SCHEMA_VERSION, content }} onChange={tick} label={label} live readOnly testId="check-text" />

  const { outcome, criteria, rest } = parts
  const counted = countCriteria(criteria?.blocks ?? [])
  return (
    <>
      <CheckPanel missing={missing}>
        {outcome && (
          <section aria-label={outcome.title}>
            <h2 className={styles.outcome}>{outcome.title}</h2>
            <div className={styles.part}>{textOf(outcome.blocks, outcome.title)}</div>
          </section>
        )}
        {criteria && (
          <section aria-label={criteria.title}>
            <div className={styles.criteriaHead}>
              <h2 className={styles.criteria}>{criteria.title}</h2>
              {counted.total > 0 && <CriteriaMeter {...counted} />}
            </div>
            <div className={`${styles.part} ${styles.list}`}>{textOf(criteria.blocks, criteria.title)}</div>
          </section>
        )}
      </CheckPanel>
      {/* With something missing, the description itself is what there is to check: nothing is folded. */}
      {phone && !missing
        ? sections.map((s) => s.title
          ? <FoldedSection key={s.id} section={s} open={open.includes(s.title)} onToggle={() => onToggle(s.title)}>{textOf(s.blocks, s.title)}</FoldedSection>
          : <div key={s.id} className={`${styles.part} ${styles.rest}`}>{textOf(s.blocks, 'Description')}</div>)
        : rest.length > 0 && <div className={`${styles.part} ${styles.rest}`}>{textOf(rest, 'Rest of the description')}</div>}
    </>
  )
}

/** The panel over the description, which also says what is missing. */
export function CheckPanel({ missing, children }: { missing?: string; children?: ReactNode }) {
  return (
    <section className={styles.panel} aria-label="What to check" data-testid="check-panel">
      {missing && <p className={styles.missing} data-testid="check-missing">{missing}</p>}
      {children}
    </section>
  )
}

/** The phone's fold: a 44px line with the section's title. */
function FoldedSection({ section, open, onToggle, children }: { section: Fold; open: boolean; onToggle: () => void; children: ReactNode }) {
  const id = useId()
  return (
    <div className={styles.fold}>
      <h2 className={styles.foldHead}>
        <button type="button" className={styles.foldToggle} aria-expanded={open} aria-controls={open ? id : undefined} onClick={onToggle}>
          <span className={styles.chevron} aria-hidden="true"><ChevronRightIcon size={15} /></span>
          {section.title}
        </button>
      </h2>
      {open && <div id={id} className={`${styles.part} ${styles.foldText}`}>{children || <p className={styles.missing}>Nothing is written here.</p>}</div>}
    </div>
  )
}
