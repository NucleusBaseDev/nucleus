import { useEffect, useId, useMemo, useRef, useState, type ReactNode } from 'react'
import { NucleusEditor, type NucleusEditorProps } from '../../../editor/Editor'
import type { CopyHeading } from '../../../editor/headingCopy'
import { docToEditor } from '../../../editor/mapping'
import { choicesIn } from '../../../editor/schema/choices'
import { SCHEMA_VERSION, type Doc, type DocNode } from '../../../editor/schema/model'
import { IconButton } from '../../../ui/Button'
import { CriteriaMeter } from '../../../ui/CriteriaMeter'
import { ChevronRightIcon, CopyIcon } from '../../../ui/icons'
import { useIsPhone } from '../../../ui/useIsPhone'
import { arrange, countCriteria, folds, missingWords, type Fold, type Section } from './sections'
import styles from './CheckDescription.module.css'

type EditorProps = Pick<NucleusEditorProps, 'links' | 'files' | 'allowHTMLPreview' | 'tickable' | 'onCopyHeading'>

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
  /** Called with the choices of all parts together, in the order they are written in, as an editor's onChoices is. */
  onChoices: (choices: string | null) => void
  /** Called with a reader for the whole description, in its own order, after a box was ticked. */
  onTick: (read: () => Doc) => void
}) {
  // By title: an agent that rewrites the description gives its headings new ids.
  const [open, setOpen] = useState<string[]>([])
  const toggle = (title: string) => setOpen((all) => (all.includes(title) ? all.filter((t) => t !== title) : [...all, title]))
  return <Parts key={version} {...props} open={open} onToggle={toggle} />
}

function Parts({ description, onChoices, onTick, open, onToggle, ...editor }: EditorProps & {
  description: Doc
  onChoices: (choices: string | null) => void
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
  const choices = useMemo(() => choicesIn(blocks), [blocks])
  useEffect(() => onChoices(choices), [onChoices, choices])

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
            <div className={styles.outcomeHead}>
              <h2 className={styles.outcome}>{outcome.title}</h2>
              <CopySection section={outcome} onCopy={editor.onCopyHeading} />
            </div>
            <div className={styles.part}>{textOf(outcome.blocks, outcome.title)}</div>
          </section>
        )}
        {criteria && (
          <section aria-label={criteria.title}>
            <div className={styles.criteriaHead}>
              <h2 className={styles.criteria}>{criteria.title}</h2>
              {counted.total > 0 && <CriteriaMeter {...counted} />}
              <CopySection section={criteria} onCopy={editor.onCopyHeading} />
            </div>
            <div className={`${styles.part} ${styles.list}`}>{textOf(criteria.blocks, criteria.title)}</div>
          </section>
        )}
      </CheckPanel>
      {/* With something missing, the description itself is what there is to check: nothing is folded. */}
      {phone && !missing
        ? sections.map((s) => s.title
          ? <FoldedSection key={s.id} section={s} open={open.includes(s.title)} onToggle={() => onToggle(s.title)} onCopy={editor.onCopyHeading}>{textOf(s.blocks, s.title)}</FoldedSection>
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

/** What the text's own headings have beside them (editor/headingCopy.ts), for one that is drawn here. */
function CopySection({ section, onCopy }: { section: Section; onCopy?: CopyHeading }) {
  const { heading } = section
  if (!onCopy || !heading) return null
  return (
    <IconButton size="small" className={styles.copy} aria-label="Copy this heading for an agent" aria-description={section.title} onClick={() => onCopy(heading)}>
      <CopyIcon size={16} />
    </IconButton>
  )
}

/** The phone's fold: a 44px line with the section's title. */
function FoldedSection({ section, open, onToggle, onCopy, children }: { section: Fold; open: boolean; onToggle: () => void; onCopy?: CopyHeading; children: ReactNode }) {
  const id = useId()
  return (
    <div className={styles.fold}>
      <div className={styles.foldHead}>
        <h2 className={styles.foldTitle}>
          <button type="button" className={styles.foldToggle} aria-expanded={open} aria-controls={open ? id : undefined} onClick={onToggle}>
            <span className={styles.chevron} aria-hidden="true"><ChevronRightIcon size={15} /></span>
            {section.title}
          </button>
        </h2>
        <CopySection section={section} onCopy={onCopy} />
      </div>
      {open && <div id={id} className={`${styles.part} ${styles.foldText}`}>{children || <p className={styles.missing}>Nothing is written here.</p>}</div>}
    </div>
  )
}
