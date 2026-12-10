import { createBrowserRouter } from 'react-router-dom';
import MainLayout from './layouts/MainLayout';
import RequireAuth from './RequireAuth';
import HomePage from '../routes/HomePage';
import AboutPage from '../features/about/AboutPage';
import SignInPage from '../features/auth/SignInPage';
import SignUpPage from '../features/auth/SignUpPage';
import CartPage from '../features/cart/CartPage';
import CheckoutPage from '../features/cart/CheckoutPage';

export const router = createBrowserRouter([
  // Pages that show the navbar
  {
    element: <MainLayout />,
    children: [
      { path: '/', element: <HomePage /> },
      { path: '/about', element: <AboutPage /> },
      { path: '/cart', element: <CartPage /> },
      // Pages that need a signed-in user
      {
        element: <RequireAuth />,
        children: [{ path: '/checkout', element: <CheckoutPage /> }],
      },
    ],
  },
  // Pages without the navbar
  { path: '/signin', element: <SignInPage /> },
  { path: '/signup', element: <SignUpPage /> },
]);