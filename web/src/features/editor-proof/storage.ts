import { asDoc, loadableDoc } from '../../editor/mapping'
import type { Doc } from '../../editor/schema/model'
import { SAMPLE_DOC } from './sample'

import { PROOF_STORAGE_KEY } from './key'

function storage(): Storage | undefined {
  try {
    return window.localStorage
  } catch {
    return undefined
  }
}

export interface ProofStart {
  doc: Doc
  /**
   * False when a stored value exists but cannot be loaded: the page then
   * shows the sample and must not save over the stored value.
   */
  canSave: boolean
}

/** The stored proof document, or the sample seed on first open or when the stored value cannot be loaded. */
export function loadProofDoc(): ProofStart {
  let raw: string | null | undefined
  try {
    raw = storage()?.getItem(PROOF_STORAGE_KEY)
  } catch {
    raw = null
  }
  if (!raw) return { doc: SAMPLE_DOC, canSave: true }
  try {
    const parsed = asDoc(JSON.parse(raw))
    const doc = parsed && loadableDoc(parsed)
    if (doc) return { doc, canSave: true }
  } catch {
    // Not JSON: keep the stored value untouched and show the sample.
  }
  return { doc: SAMPLE_DOC, canSave: false }
}

export function saveProofDoc(doc: Doc) {
  try {
    storage()?.setItem(PROOF_STORAGE_KEY, JSON.stringify(doc))
  } catch {
    // Quota or blocked storage: the page keeps working, it just won't persist.
  }
}
