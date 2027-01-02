import { useRef, useState } from 'react'
import { defaultDir, GROUP_FIELDS, GROUP_NAME, SORT_FIELDS, SORT_NAME, type ListView } from '../../data/issueView'
import { BottomSheet } from '../../ui/BottomSheet'
import { RadioGroup } from '../../ui/CheckBox'
import { MoreMenu } from '../../ui/MoreMenu'

const SORTS = SORT_FIELDS.map((value) => ({ value, label: SORT_NAME[value] }))
const GROUPS = GROUP_FIELDS.map((value) => ({ value, label: GROUP_NAME[value] }))
const DIRECTIONS = [{ value: 'asc', label: 'Ascending' }, { value: 'desc', label: 'Descending' }] as const

/**
 * The "⋯" menu of List and Board on the phone and a tablet: Sort and Group, each with its choice
 * and a sheet to change it, and Collapse all. A choice applies at once; the
 * sheet stays for the next one. `onToggleAll` is left out where no groups fold.
 */
export function ViewMoreMenu({ view, onView, allFolded, onToggleAll }: {
  view: ListView
  onView: (v: ListView) => void
  allFolded: boolean
  onToggleAll?: () => void
}) {
  const [open, setOpen] = useState<'sort' | 'group' | null>(null)
  const button = useRef<HTMLButtonElement>(null)
  const sheet = { titled: true, onClose: () => setOpen(null), returnFocus: () => button.current?.focus() }
  return (
    <>
      <MoreMenu
        buttonRef={button}
        testId="view-more"
        actions={[
          { label: `Sort: ${SORT_NAME[view.sort]}`, run: () => setOpen('sort'), testId: 'sort-button' },
          { label: `Group: ${GROUP_NAME[view.group]}`, run: () => setOpen('group'), testId: 'group-button' },
          ...(onToggleAll ? [{ label: allFolded ? 'Expand all' : 'Collapse all', run: onToggleAll, testId: 'fold-all' }] : []),
        ]}
      />
      {open === 'sort' && (
        <BottomSheet title="Sort" testId="sort-menu" {...sheet}>
          <RadioGroup label="Sort by" hideLabel options={SORTS} value={view.sort} onChange={(sort) => onView({ ...view, sort, dir: defaultDir(sort) })} />
          {view.sort !== 'manual' && <RadioGroup label="Order" options={DIRECTIONS} value={view.dir} onChange={(dir) => onView({ ...view, dir })} />}
        </BottomSheet>
      )}
      {open === 'group' && (
        <BottomSheet title="Group" testId="group-menu" {...sheet}>
          <RadioGroup label="Group by" hideLabel options={GROUPS} value={view.group} onChange={(group) => onView({ ...view, group })} />
        </BottomSheet>
      )}
    </>
  )
}
