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
  /** Crisp data-series colour optimized for Japanese high-density grid clarity */
  color: string
  /** true for categories that describe off-screen life */
  life: boolean
}

export const CATEGORIES: CategoryInfo[] = [
  { key: 'work', name: '工作', color: '#1d4ed8', life: false },
  { key: 'study', name: '学习', color: '#0f766e', life: false },
  { key: 'leisure', name: '娱乐', color: '#c80010', life: false },
  { key: 'social', name: '社交', color: '#7e22ce', life: false },
  { key: 'tools', name: '工具', color: '#475569', life: false },
  { key: 'sleep', name: '睡眠', color: '#3730a3', life: true },
  { key: 'meal', name: '吃饭', color: '#b45309', life: true },
  { key: 'exercise', name: '运动', color: '#15803d', life: true },
  { key: 'commute', name: '通勤/外出', color: '#6d4c41', life: true },
  { key: 'reading', name: '阅读', color: '#0369a1', life: true },
  { key: 'rest', name: '休息', color: '#4d7c0f', life: true },
  { key: 'other', name: '其他', color: '#64748b', life: false },
]

const byKey = new Map<string, CategoryInfo>(CATEGORIES.map((c) => [c.key, c]))

export function category(key: string | null | undefined): CategoryInfo {
  return byKey.get(key ?? '') ?? byKey.get('other')!
}

export const categoryName = (key: string | null | undefined) => category(key).name
export const categoryColor = (key: string | null | undefined) => category(key).color

/** Full quick-tag catalog for offline cards. */
export const QUICK_TAGS: { label: string; category: CategoryKey }[] = [
  { label: '吃饭', category: 'meal' },
  { label: '午休', category: 'rest' },
  { label: '运动', category: 'exercise' },
  { label: '通勤', category: 'commute' },
  { label: '阅读', category: 'reading' },
  { label: '睡眠', category: 'sleep' },
  { label: '其他', category: 'other' },
]

/**
 * Returns <= 4 contextual top quick tags based on time of day so offline cards
 * never overwhelm working memory with an 8-button wall.
 */
export function contextualQuickTags(startedAt: number): {
  primary: { label: string; category: CategoryKey }[]
  more: { label: string; category: CategoryKey }[]
} {
  const h = new Date(startedAt).getHours()
  let preferred: CategoryKey[]
  if (h >= 23 || h < 8) {
    preferred = ['sleep', 'rest', 'reading', 'other']
  } else if (h >= 11 && h <= 14) {
    preferred = ['meal', 'rest', 'commute', 'exercise']
  } else if (h >= 17 && h <= 20) {
    preferred = ['meal', 'commute', 'exercise', 'rest']
  } else {
    preferred = ['commute', 'exercise', 'reading', 'rest']
  }
  const primary = preferred
    .map((cat) => QUICK_TAGS.find((t) => t.category === cat)!)
    .filter(Boolean)
  const used = new Set(primary.map((t) => t.category))
  const more = QUICK_TAGS.filter((t) => !used.has(t.category))
  return { primary, more }
}
