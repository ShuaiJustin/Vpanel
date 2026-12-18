const names = new Map([['plan-paid', '月度套餐'], ['plan-paid365', '年度套餐']])

export function displayPlanName(name) {
  return names.get(name) || name
}

export function displayPlanDescription(plan) {
  if (!names.has(plan.name) || (plan.description && plan.description !== 'portal subscription')) return plan.description
  return '有效期 ' + plan.duration + ' 天，流量额度以套餐详情为准。'
}
