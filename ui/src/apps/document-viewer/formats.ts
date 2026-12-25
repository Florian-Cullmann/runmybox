export function documentKind(name: string) {
  if (/\.txt$/i.test(name)) return 'text'
  if (/\.csv$/i.test(name)) return 'csv'
  if (/\.pdf$/i.test(name)) return 'pdf'
}
