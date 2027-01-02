import { useRouterState } from '@tanstack/react-router'
import { useRef, useState, type ReactNode } from 'react'
import { useCanDecided } from '../../data/access'
import { useKbContext } from '../../data/kbContext'
import { useKbTree, usePageMeta } from '../../data/kbHooks'
import { BottomSheet, SheetRow } from '../../ui/BottomSheet'
import { Button } from '../../ui/Button'
import { contentBox } from '../../ui/contentBox'
import { IssueIcon, PageIcon, PlusIcon } from '../../ui/icons'
import { NewIssueSheet, useAddedIssues, useIssueProjects } from '../issues'
import { useKbActions } from './actions'
import { TemplatePicker } from './TemplatePicker'
import styles from './PhoneNavigation.module.css'

/** Where a new page goes: the folder of the open page, else the workspace's Home. `undecided` while it isn't known whether the user may add one. */
function useNewPage() {
  const { orgId, ws } = useKbContext()
  const may = useCanDecided(orgId, { workspaceId: ws.id, kbId: ws.kbId })
  const { model } = useKbTree(orgId, ws.kbEnabled && may ? ws.id : undefined)
  const pageId = useRouterState({ select: (s) => (s.location.pathname.match(/\/page\/([^/]+)/) ?? [])[1] })
  const folder = usePageMeta(orgId, pageId)?.folderId
  const actions = useKbActions(model)
  if (!ws.kbEnabled || may === false) return { undecided: false }
  if (!model) return { undecided: true }
  const folderId = folder && (folder === model.homeId || model.folders.has(folder)) ? folder : model.homeId
  return { undecided: false, folderId, place: actions.folderName(folderId), actions }
}

/**
 * + in the middle of the phone's tab bar: asks for a new issue or a new page,
 * whichever the user may add. With neither there is no +, and the four tabs
 * share the bar; until that is known its place stays empty, so they don't move.
 * Gives + itself and what it opened apart, for that outlives the bar: on a phone
 * that is turned (`shown` turns false), a new issue that has text stays open
 * until it is closed.
 */
export function usePhoneAdd(shown: boolean): { button: ReactNode; sheets: ReactNode } {
  const issue = useIssueProjects()
  const page = useNewPage()
  const button = useRef<HTMLButtonElement>(null)
  const [step, setStep] = useState<'ask' | 'issue' | 'template' | null>(null)
  const draft = useState('')
  const typed = !!draft[0].trim()
  const [wasShown, setWasShown] = useState(shown)
  if (wasShown !== shown) {
    setWasShown(shown)
    if (!shown && !(step === 'issue' && typed)) setStep(null)
  }
  // The project picked for the text that waits in the closed sheet; without text the next issue starts anew.
  const [picked, pick] = useState<string>()
  const start = (typed && issue.choices.find((p) => p.id === picked)) || issue.first
  const onAdded = useAddedIssues()
  // What was chosen in the sheet takes the focus, not +.
  const chosen = useRef(false)
  const close = () => setStep(null)
  const focusButton = () => (button.current ?? contentBox())?.focus()
  if (!start && !page.actions) return { button: issue.undecided || page.undecided ? <span /> : null, sheets: null }
  const newPage = () => {
    if (!page.actions) return
    chosen.current = true
    if (page.actions.templates().length) return setStep('template')
    close()
    page.actions.newPage(page.folderId)
  }
  const plus = (
    <Button ref={button} kind="main" className={styles.add} aria-label="New" aria-haspopup="dialog" aria-expanded={step === 'ask'} onClick={() => { chosen.current = false; setStep('ask') }} data-testid="phone-add">
      <PlusIcon size={22} />
    </Button>
  )
  const sheets = (
    <>
      {step === 'ask' && (
        <BottomSheet title="New" testId="add-sheet" onClose={close} returnFocus={() => { if (!chosen.current) focusButton() }}>
          {start && <SheetRow icon={<IssueIcon size={20} />} name="New issue" detail={`in ${start.name}`} onClick={() => { chosen.current = true; pick(start.id); setStep('issue') }} testId="add-issue" />}
          {page.actions && <SheetRow icon={<PageIcon size={20} />} name="New page" detail={`in ${page.place}`} onClick={newPage} testId="add-page" />}
        </BottomSheet>
      )}
      {step === 'issue' && start && <NewIssueSheet projects={issue.choices} project={issue.choices.find((p) => p.id === picked) ?? start} onPick={pick} draft={draft} onAdded={onAdded} onClose={close} returnFocus={focusButton} />}
      {step === 'template' && page.actions && (
        <TemplatePicker
          folder={page.place}
          templates={page.actions.templates()}
          onPick={(template) => {
            close()
            if (template) page.actions.newPageFrom(page.folderId, template)
            else page.actions.newPage(page.folderId)
          }}
          onClose={() => {
            close()
            requestAnimationFrame(focusButton)
          }}
        />
      )}
    </>
  )
  return { button: plus, sheets }
}
