import { ProfileForm } from '@/app/profiles/shared.tsx';
import { getProfile } from '@/lib/service/index.ts';
import { page } from '@/lib/web/page.ts';

export default page(({ app, user, id }) => <ProfileForm profile={getProfile(app, user, id('profileId'))} />, { root: true });
