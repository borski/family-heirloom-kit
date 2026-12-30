const common = [
  ['punctuation', /[\u2014\u2013\x3b]/u],
  ['stock phrase', /\b(?:tapestry|delv(?:e[ds]?|ing)|leverage[ds]?|testament to|quietly|rich history|stands as (?:a|an)\b|in the heart of|woven into|journey through|remarkably)\b/i],
  ['research jargon', /\b(?:research wave|confidence score|archive metadata|GEDCOM|MCP|source packet|evidence wave|OCR|blind read|provenance chain)\b/i]
]
const first = text => /\b(?:I|me|my|mine|myself|we|us|our|ours|ourselves)\b/i.test(text.replace(/\bUS\b/g, ' '))
const second = /\b(?:you|your|yours|yourself|yourselves)\b/i

export function lint(text, voice = 'chronicle') {
  if (!['personal', 'chronicle'].includes(voice)) throw new Error('Unknown voice')
  const errors = []
  for (const [n, line] of text.split(/\r?\n/).entries()) {
    for (const [label, re] of common) if (re.test(line)) errors.push(`${n + 1}: ${label}`)
    if (second.test(line) || (voice === 'chronicle' && first(line))) errors.push(`${n + 1}: narrator pronoun`)
  }
  if (voice === 'personal' && !first(text)) errors.push('Missing first person narrator')
  return errors
}

export function checkProse(archive, voice) {
  const en = text => typeof text === 'string' ? text : text?.en
  const text = archive.people.filter(p => !p.living).map(p => en(voice === 'personal' ? p.personal ?? p.bio : p.bio))
    .concat((archive.chapters ?? []).map(chapter => en(chapter.body)))
    .filter(Boolean).join('\n')
  const issues = lint(text, voice)
  if (issues.length) throw new Error(issues.join('\n'))
}

if (import.meta.main) {
  const [, , file, flag, voice] = Bun.argv
  const issues = lint(await Bun.file(file).text(), flag === '--voice' ? voice : 'chronicle')
  if (issues.length) throw new Error(issues.join('\n'))
}
