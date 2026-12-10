export type User = {
  id: string;
  name: string;
  email: string;
  role: 'shop' | 'supplier';
};

let currentUser: User | null = null;
const listeners = new Set<() => void>();

export function getUser(): User | null {
  return currentUser;
}

export function setUser(user: User | null): void {
  currentUser = user;
  listeners.forEach((listener) => listener());
}

export function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}