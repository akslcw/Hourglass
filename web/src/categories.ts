/** Shared category table (docs/api.md § Categories). Single source of truth for names + colours. */
export type CategoryKey =
  | 'work'
  | 'study'
  | 'leisure'
  | 'social'
  | 'tools'
  | 'sleep'
  | 'meal'
  | 'exercise'
  | 'commute'
  | 'reading'
  | 'rest'
  | 'other'

export interface CategoryInfo {
  key: CategoryKey
  name: string
  /** main colour (works on light and dark backgrounds) */
  color: string
  /** true for categories that describe off-screen life */
  life: boolean
}

export const CATEGORIES: CategoryInfo[] = [
  { key: 'work', name: '工作', color: '#4f7cac', life: false },
  { key: 'study', name: '学习', color: '#5b9a8b', life: false },
  { key: 'leisure', name: '娱乐', color: '#e07a5f', life: false },
  { key: 'social', name: '社交', color: '#c38fc9', life: false },
  { key: 'tools', name: '工具', color: '#8d99ae', life: false },
  { key: 'sleep', name: '睡眠', color: '#5c6bc0', life: true },
  { key: 'meal', name: '吃饭', color: '#e9b44c', life: true },
  { key: 'exercise', name: '运动', color: '#6aa84f', life: true },
  { key: 'commute', name: '通勤/外出', color: '#a1887f', life: true },
  { key: 'reading', name: '阅读', color: '#b5838d', life: true },
  { key: 'rest', name: '休息', color: '#81b29a', life: true },
  { key: 'other', name: '其他', color: '#a8a29e', life: false },
]

const byKey = new Map<string, CategoryInfo>(CATEGORIES.map((c) => [c.key, c]))

export function category(key: string | null | undefined): CategoryInfo {
  return byKey.get(key ?? '') ?? byKey.get('other')!
}

export const categoryName = (key: string | null | undefined) => category(key).name
export const categoryColor = (key: string | null | undefined) => category(key).color

/** Quick tags offered on offline cards. */
export const QUICK_TAGS: { label: string; category: CategoryKey }[] = [
  { label: '吃饭', category: 'meal' },
  { label: '运动', category: 'exercise' },
  { label: '午休', category: 'rest' },
  { label: '通勤', category: 'commute' },
  { label: '阅读', category: 'reading' },
  { label: '睡眠', category: 'sleep' },
  { label: '其他', category: 'other' },
]
