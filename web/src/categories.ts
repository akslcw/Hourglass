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
  /** Modern Opal / Apple Screen Time inspired harmonic palette */
  color: string
  life: boolean
}

export const CATEGORIES: CategoryInfo[] = [
  { key: 'work', name: '工作', color: '#3b63f6', life: false },
  { key: 'study', name: '学习', color: '#0ea5a4', life: false },
  { key: 'leisure', name: '娱乐', color: '#f45d48', life: false },
  { key: 'social', name: '社交', color: '#9b6bff', life: false },
  { key: 'tools', name: '工具', color: '#64748b', life: false },
  { key: 'sleep', name: '睡眠', color: '#4f46e5', life: true },
  { key: 'meal', name: '吃饭', color: '#f59e0b', life: true },
  { key: 'exercise', name: '运动', color: '#16a34a', life: true },
  { key: 'commute', name: '通勤/外出', color: '#8b6f5c', life: true },
  { key: 'reading', name: '阅读', color: '#0284c7', life: true },
  { key: 'rest', name: '休息', color: '#52b788', life: true },
  { key: 'other', name: '其他', color: '#94a3b8', life: false },
]

const byKey = new Map<string, CategoryInfo>(CATEGORIES.map((c) => [c.key, c]))

export function category(key: string | null | undefined): CategoryInfo {
  return byKey.get(key ?? '') ?? byKey.get('other')!
}

export const categoryName = (key: string | null | undefined) => category(key).name
export const categoryColor = (key: string | null | undefined) => category(key).color

export const QUICK_TAGS: { label: string; category: CategoryKey }[] = [
  { label: '吃饭', category: 'meal' },
  { label: '午休', category: 'rest' },
  { label: '运动', category: 'exercise' },
  { label: '通勤/外出', category: 'commute' },
  { label: '阅读', category: 'reading' },
  { label: '玩手机/平板', category: 'leisure' },
  { label: '睡眠', category: 'sleep' },
  { label: '其他', category: 'other' },
]

export function contextualQuickTags(startedAt: number): {
  primary: { label: string; category: CategoryKey }[]
  more: { label: string; category: CategoryKey }[]
} {
  const h = new Date(startedAt).getHours()
  let preferred: CategoryKey[]
  if (h >= 23 || h < 8) {
    preferred = ['sleep', 'rest', 'reading']
  } else if (h >= 11 && h <= 14) {
    preferred = ['meal', 'rest', 'commute']
  } else if (h >= 17 && h <= 20) {
    preferred = ['meal', 'exercise', 'commute']
  } else {
    preferred = ['rest', 'exercise', 'commute']
  }
  const primary = preferred.map((cat) => QUICK_TAGS.find((t) => t.category === cat)!).filter(Boolean)
  const used = new Set(primary.map((t) => t.category))
  const more = QUICK_TAGS.filter((t) => !used.has(t.category))
  return { primary, more }
}
