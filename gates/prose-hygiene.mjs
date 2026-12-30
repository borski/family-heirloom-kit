const common = [
  ['punctuation', /[\u2014\u2013\x3b]/u],
  ['stock phrase', /\b(?:tapestry|delv(?:e[ds]?|ing)|leverage[ds]?|testament to|quietly|rich history|stands as (?:a|an)\b|in the heart of|woven into|journey through|remarkably)\b/i],
  ['research jargon', /\b(?:research wave|confidence score|archive metadata|GEDCOM|MCP|source packet|evidence wave|OCR|blind read|provenance chain)\b/i]
]
const first = text => /\b(?:I|me|my|mine|myself|we|us|our|ours|ourselves)\b/i.test(text.replace(/\bUS\b/g, ' '))
const second = /\b(?:you|your|yours|yourself|yourselves)\b/i

function issuesFor(stories, voice) {
  if (!['personal', 'chronicle'].includes(voice)) throw new Error('Unknown voice')
  const errors = []
  let narrator = false
  for (const [id, text] of stories) {
    if (!text) continue
    narrator ||= first(text)
    for (const [label, re] of common) if (re.test(text)) errors.push(`${id}: ${label}`)
    if (second.test(text) || (voice === 'chronicle' && first(text))) errors.push(`${id}: narrator pronoun`)
  }
  if (voice === 'personal' && !narrator) errors.push('Missing first person narrator')
  return errors
}

export function lint(text, voice = 'chronicle') {
  return issuesFor(text.split(/\r?\n/).map((line, n) => [n + 1, line]), voice)
}

export function checkProse(archive, voice = 'chronicle') {
  const en = text => typeof text === 'string' ? text : text?.en
  const stories = archive.people.filter(p => !p.living).map(p => [p.id, en(voice === 'personal' ? p.personal ?? p.bio : p.bio)])
  for (const [i, chapter] of (archive.chapters ?? []).entries()) stories.push([`chapter ${i + 2}`, en(chapter.body)])
  const issues = issuesFor(stories, voice)
  if (issues.length) throw new Error(issues.join('\n'))
}

if (import.meta.main) {
  const [, , file, flag, voice] = Bun.argv
  const issues = lint(await Bun.file(file).text(), flag === '--voice' ? voice : 'chronicle')
  if (issues.length) throw new Error(issues.join('\n'))
}
