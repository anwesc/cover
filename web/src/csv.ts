import Papa from 'papaparse'
import { parseRules, type Rule } from './domain.ts'

export function parseCSV(text: string) {
  const result = Papa.parse<string[]>(text, {
    delimiter: ',',
    skipEmptyLines: true,
  })
  if (result.errors.length) throw new Error('CSV 引号或字段格式错误')
  const rows = result.data
  if (rows[0]?.join(',').toLowerCase() === 'value,regex,ignorecase')
    rows.shift()
  const flag = (v = '') => {
    if (!/^(?:true|false|1|0)?$/i.test(v))
      throw new Error('CSV 选项应为 true、false、1 或 0')
    return /^(?:1|true)$/i.test(v)
  }
  return parseRules(
    JSON.stringify(
      rows.map(([value, regex, ignoreCase, ...extra]) => {
        if (extra.length)
          throw new Error('CSV 最多三列：value,regex,ignoreCase')
        return { value, regex: flag(regex), ignoreCase: flag(ignoreCase) }
      }),
    ),
    true,
  )
}

export function exportCSV(rules: Rule[]) {
  return Papa.unparse(
    { fields: ['value', 'regex', 'ignoreCase'], data: rules },
    { escapeFormulae: true },
  )
}
