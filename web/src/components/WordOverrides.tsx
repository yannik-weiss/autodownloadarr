import { useState, type FormEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import type { ProfileWords, WordOverrides } from '../api/types'
import { splitList, textToWords, wordsToText } from '../format'
import { errorMessage } from '../i18n'
import { Alert, Button, Checkbox, Field, Input, Select } from './ui'

type Props = {
  overrides?: WordOverrides
  profile: ProfileWords
  onSave: (o: WordOverrides) => void
  saving: boolean
  saved: boolean
  error: unknown
}

/** Edits the word rules that replace those of the profile for one title. */
export function WordOverridesForm({ overrides: o = {}, profile, onSave, saving, saved, error }: Props) {
  const { t } = useTranslation()
  const [required, setRequired] = useState(o.required !== undefined)
  const [requiredText, setRequiredText] = useState((o.required?.words ?? profile.requiredWords).join(', '))
  const [mode, setMode] = useState<'any' | 'all'>(o.required?.mode ?? profile.requiredMode)
  const [forbidden, setForbidden] = useState(o.forbidden !== undefined)
  const [forbiddenText, setForbiddenText] = useState((o.forbidden ?? profile.forbiddenWords).join(', '))
  const [preferred, setPreferred] = useState(o.preferred !== undefined)
  const [preferredText, setPreferredText] = useState(wordsToText(o.preferred ?? profile.preferredWords))

  const submit = (e: FormEvent) => {
    e.preventDefault()
    onSave({
      required: required ? { words: splitList(requiredText), mode } : undefined,
      forbidden: forbidden ? splitList(forbiddenText) : undefined,
      preferred: preferred ? textToWords(preferredText) : undefined,
    })
  }
  const inherited = (value: string) => (
    <p className="text-xs text-muted">{t('wordOverrides.fromProfile', { name: profile.name, value: value || t('wordOverrides.none') })}</p>
  )

  return (
    <form onSubmit={submit} className="space-y-5">
      <p className="text-sm text-muted">{t('wordOverrides.description')}</p>
      {error != null && <Alert>{errorMessage(t, error)}</Alert>}
      {saved && <Alert tone="success">{t('settings.saved')}</Alert>}
      <Rule label={t('wordOverrides.required')} checked={required} onToggle={setRequired}>
        {required ? (
          <div className="grid gap-3 sm:grid-cols-[2fr_1fr]">
            <Field id="override-required" label={t('wordOverrides.required')} hint={t('settings.profile.requiredWordsHint')}>
              <Input id="override-required" placeholder="German" value={requiredText} onChange={(e) => setRequiredText(e.target.value)} />
            </Field>
            <Field id="override-mode" label={t('settings.profile.requiredMode')}>
              <Select id="override-mode" value={mode} onChange={(e) => setMode(e.target.value as 'any' | 'all')}>
                <option value="any">{t('settings.profile.modeAny')}</option>
                <option value="all">{t('settings.profile.modeAll')}</option>
              </Select>
            </Field>
          </div>
        ) : (
          inherited(profile.requiredWords.join(', '))
        )}
      </Rule>
      <Rule label={t('wordOverrides.forbidden')} checked={forbidden} onToggle={setForbidden}>
        {forbidden ? (
          <Field id="override-forbidden" label={t('wordOverrides.forbidden')} hint={t('settings.profile.forbiddenWordsHint')}>
            <Input id="override-forbidden" placeholder="LD, MD, Subbed" value={forbiddenText} onChange={(e) => setForbiddenText(e.target.value)} />
          </Field>
        ) : (
          inherited(profile.forbiddenWords.join(', '))
        )}
      </Rule>
      <Rule label={t('wordOverrides.preferred')} checked={preferred} onToggle={setPreferred}>
        {preferred ? (
          <Field id="override-preferred" label={t('wordOverrides.preferred')} hint={t('settings.profile.preferredWordsHint')}>
            <Input id="override-preferred" placeholder="DL=100, x265=20" value={preferredText} onChange={(e) => setPreferredText(e.target.value)} />
          </Field>
        ) : (
          inherited(wordsToText(profile.preferredWords))
        )}
      </Rule>
      <div className="flex justify-end">
        <Button type="submit" className="w-full sm:w-auto" loading={saving}>
          {t('common.save')}
        </Button>
      </div>
    </form>
  )
}

function Rule({ label, checked, onToggle, children }: { label: string; checked: boolean; onToggle: (v: boolean) => void; children: ReactNode }) {
  const { t } = useTranslation()
  return (
    <fieldset className="space-y-2">
      <legend className="sr-only">{label}</legend>
      <Checkbox label={`${label}: ${t('wordOverrides.override')}`} checked={checked} onChange={(e) => onToggle(e.target.checked)} />
      <div className="pl-7">{children}</div>
    </fieldset>
  )
}
