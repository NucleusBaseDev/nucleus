import type { AnyExtension } from '@tiptap/core'
import { BulletList, ListItem, ListKeymap } from '@tiptap/extension-list'
import { StarterKit } from '@tiptap/starter-kit'
import { BlockId } from './blockId'
import { Callout } from './callout'
import { CodeBlock } from './codeBlock'
import { HTMLBlock } from './htmlBlock'
import { Code, Highlight, Link } from './marks'
import { Attachment, Image, VideoEmbed } from './media'
import { IssueRef, PageLink, SectionLink } from './references'
import { Table, TableCell, TableHeader, TableRow } from './table'
import { TaskItem } from './taskItem'
import { TaskList } from './taskList'
import { Blockquote, Heading, OrderedList } from './text'
import { Toggle, ToggleKeys, ToggleSummary } from './toggle'

/**
 * The editor schema: one extension per doc type, named and shaped exactly
 * as the internal/doc registry, plus block ids. No node views here, so it
 * also runs headless (tests).
 */
export function schemaExtensions(): AnyExtension[] {
  return [
    StarterKit.configure({
      // Replaced below by doc-shaped versions, or not in the doc at all.
      blockquote: false,
      bulletList: false,
      code: false,
      codeBlock: false,
      heading: false,
      link: false,
      listItem: false,
      listKeymap: false,
      orderedList: false,
      trailingNode: false,
      underline: false,
    }),
    Heading,
    Blockquote,
    BulletList,
    OrderedList,
    ListItem,
    ListKeymap,
    TaskList,
    TaskItem.configure({ nested: true }),
    Table,
    TableRow,
    TableHeader,
    TableCell,
    CodeBlock,
    HTMLBlock,
    Callout,
    Toggle,
    ToggleSummary,
    ToggleKeys,
    Image,
    Attachment,
    VideoEmbed,
    PageLink,
    SectionLink,
    IssueRef,
    Link,
    Highlight,
    Code,
    BlockId,
  ]
}
