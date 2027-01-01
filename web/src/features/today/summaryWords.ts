/** After the day in Today's header: how much is due, and how much of it is late. */
export function summaryWords(due: number, overdue: number): string {
  if (!due) return 'Nothing due'
  if (overdue === due) return `${due} overdue`
  return overdue ? `${due} due, ${overdue} of them overdue` : `${due} due`
}
