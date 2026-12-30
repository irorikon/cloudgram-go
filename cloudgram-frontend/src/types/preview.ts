export interface CellSpan {
  rowSpan: number
  colSpan: number
}

export type JsonExpandMode = 'default' | 'all' | 'none'

/** 表格预览中已合并单元格的覆盖关系 */
export interface TableMergeMeta {
  starts: Record<string, CellSpan>
  covered: Set<string>
}