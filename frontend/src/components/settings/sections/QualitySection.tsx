/**
 * @file QualitySection.tsx
 * @description Settings › Quality (admins, Frameer's settings kit): the quality profiles, each a rule set a title follows when Reel picks a
 * release (which qualities, when to stop upgrading, languages, words, sizes). A profile's line says what it allows
 * and how many titles use it; Make default and Edit sit beside it, New profile beside the group's heading. Editing is ProfileDialog.
 * Rules: one profile is always the default (new titles get it); a profile titles use cannot be deleted.
 * Used by: SettingsScreen.
 */
import { useState } from 'react';
import { reel } from '@/api/reel';
import type { Profile } from '@/api/types';
import { toast } from '@/stores/toast';
import { Group, Note, Row } from '@frameer/settings';
import { RowButton, RowButtons, Tag } from '../kit';
import { useLoad, useSaving } from '../store';
import { languageName } from '../languages';
import { ProfileDialog } from './ProfileDialog';

function summary(p: Profile): string {
  const parts = [`${p.qualities.length} ${p.qualities.length === 1 ? 'quality' : 'qualities'}`];
  if (p.upgrades && p.cutoff) parts.push(`upgrades until ${p.cutoff}`);
  if (!p.upgrades) parts.push('no upgrades');
  if (p.codec === 'efficient') parts.push('prefers H.265 or AV1');
  parts.push(p.languages.length ? p.languages.map(languageName).join(', ') : 'any language');
  parts.push(`${p.titles} ${p.titles === 1 ? 'title' : 'titles'}`);
  return parts.join(' · ');
}

export function QualitySection() {
  const profiles = useLoad(reel.profiles);
  const qualities = useLoad(reel.qualities);
  const saving = useSaving();
  const [editing, setEditing] = useState<Profile | 'new' | null>(null);
  const list = profiles.data?.profiles ?? [];

  const makeDefault = async (p: Profile) => {
    const out = await saving(() => reel.updateProfile(p.id, { is_default: true }));
    if (out) profiles.reload();
  };

  return (
    <div className="space-y-6">
      {profiles.error || qualities.error ? <Note role="alert">{profiles.error || qualities.error}</Note> : null}
      <Group
        title="Profiles"
        action={
          <RowButton onClick={() => setEditing('new')} disabled={!qualities.data}>
            New profile
          </RowButton>
        }
        foot="A title follows one profile: Reel takes the best release it allows, and looks for better until the quality to stop at. New titles get the default."
      >
        {profiles.data && list.length === 0 ? <Row line="sliders" label="No profiles yet." /> : null}
        {list.map((p) => (
          <Row
            key={p.id}
            line="sliders"
            label={
              <>
                {p.name}
                {p.is_default ? <Tag>Default</Tag> : null}
              </>
            }
            name={p.name}
            hint={summary(p)}
            stack
            control={
              <RowButtons>
                {!p.is_default ? <RowButton onClick={() => void makeDefault(p)}>Make default</RowButton> : null}
                <RowButton onClick={() => setEditing(p)} disabled={!qualities.data} aria-label={`Edit ${p.name}`}>
                  Edit
                </RowButton>
              </RowButtons>
            }
          />
        ))}
      </Group>
      {editing !== null && qualities.data ? (
        <ProfileDialog
          profile={editing === 'new' ? null : editing}
          qualities={qualities.data.qualities}
          onClose={() => setEditing(null)}
          onSaved={(p) => {
            toast(`${p.name} was saved.`);
            profiles.reload();
          }}
          onRemoved={() => profiles.reload()}
        />
      ) : null}
    </div>
  );
}
