import { useSyncExternalStore } from 'react';
import { getUser, setUser, subscribe } from '../store/authStore';
import type { User } from '../store/authStore';

export function useAuth() {
  const user = useSyncExternalStore(subscribe, getUser);

  return {
    user,
    isSignedIn: user !== null,
    signIn: (u: User) => setUser(u),
    signOut: () => setUser(null),
  };
}