import { createContext, useContext } from 'react'

/** Whether the surrounding editor can be edited: node views offer no pickers or block handles when it cannot. */
export const EditableContext = createContext(true)

export const useEditable = () => useContext(EditableContext)

/** History views show source only. */
export const HTMLPreviewContext = createContext(true)
export const useHTMLPreviewAllowed = () => useContext(HTMLPreviewContext)
