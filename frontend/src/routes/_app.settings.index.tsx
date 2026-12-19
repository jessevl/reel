 
import { createFileRoute } from '@tanstack/react-router';
import { SettingsIndex } from '@/components/settings/SettingsIndex';

export const Route = createFileRoute('/_app/settings/')({ component: SettingsIndex });
