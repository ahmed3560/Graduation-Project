import { FormEvent, useEffect, useState } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { EMAIL_RE } from '../../lib/format';
import { FactoryIcon, StoreIcon, UsersIcon } from '../../components/common/icons';

const ROLES = [
  {
    icon: FactoryIcon,
    title: 'Suppliers',
    text: 'List your products with prices, stock and minimum order quantities. Receive orders from verified shops in one queue, then confirm, ship and deliver them.',
  },
  {
    icon: StoreIcon,
    title: 'Shop owners',
    text: 'Browse catalogs from active suppliers, fill your cart and place an order in a few clicks. Follow every order from placed to delivered.',
  },
  {
    icon: UsersIcon,
    title: 'Sales reps',
    text: 'Work for a supplier and order on behalf of the shops assigned to you. Onboard new shops and keep their orders moving.',
  },
];

const STEPS = [
  { title: 'Suppliers publish their catalog', text: 'Products, prices and stock are managed by the supplier and shown only when active.' },
  { title: 'Shops browse and add to cart', text: 'A cart holds products from one supplier at a time, so every order is clear and simple.' },
  { title: 'The order is placed', text: 'Prices and product names are saved with the order, so later price changes never affect it.' },
  { title: 'The supplier fulfils it', text: 'Confirm, ship and deliver. Every status change is recorded in the order history.' },
];

type Errors = { name?: string; email?: string; message?: string };

export default function AboutPage() {
  const { hash } = useLocation();
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [message, setMessage] = useState('');
  const [errors, setErrors] = useState<Errors>({});
  const [note, setNote] = useState('');

  // Links like /about#contact scroll to that section
  useEffect(() => {
    if (!hash) {
      window.scrollTo({ top: 0 });
      return;
    }
    document.getElementById(hash.slice(1))?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }, [hash]);

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    const nameOk = name.trim().length >= 2;
    const emailOk = EMAIL_RE.test(email.trim());
    const messageOk = message.trim().length >= 10;
    setErrors({
      name: nameOk ? '' : 'Please enter your name.',
      email: emailOk ? '' : 'Enter a valid email address.',
      message: messageOk ? '' : 'Please write at least 10 characters.',
    });
    // Demo only: there is no server yet, so nothing is sent
    if (nameOk && emailOk && messageOk) {
      setNote(`Thanks ${name.trim().split(/\s+/)[0]}, your message was received (demo).`);
      setName('');
      setEmail('');
      setMessage('');
    } else {
      setNote('');
    }
  }

  return (
    <main className="cart-page about-page">
      <nav className="crumbs" aria-label="Breadcrumb">
        <Link to="/">Home</Link>
        <span aria-hidden="true">&rsaquo;</span>
        <span className="cur">About</span>
      </nav>
      <h1 className="cart-title">About Wasla</h1>

      <section className="about-intro" aria-labelledby="about-who">
        <h2 id="about-who">One marketplace for wholesale trade</h2>
        <p>
          Wasla connects <b>suppliers</b>, <b>shop owners</b> and <b>sales reps</b> in a single place. Instead of
          phone calls, messages and paper notes, everyone works from the same catalog and the same order
          history, so orders are faster to place and easier to follow.
        </p>
        <p>
          Our goal is simple: make buying and selling in bulk clear, reliable and fair for every side of the
          deal.
        </p>
      </section>

      <section aria-labelledby="about-roles">
        <h2 id="about-roles" className="about-heading">Who it is for</h2>
        <div className="about-roles">
          {ROLES.map(({ icon: Icon, title, text }) => (
            <article className="about-role" key={title}>
              <div className="about-role-icon"><Icon /></div>
              <h3>{title}</h3>
              <p>{text}</p>
            </article>
          ))}
        </div>
      </section>

      <section className="about-how" aria-labelledby="about-how-title">
        <h2 id="about-how-title">How it works</h2>
        <ol className="about-steps">
          {STEPS.map((s, i) => (
            <li key={s.title}>
              <span className="about-step-num">{i + 1}</span>
              <div>
                <h3>{s.title}</h3>
                <p>{s.text}</p>
              </div>
            </li>
          ))}
        </ol>
      </section>

      <section id="contact" className="about-contact" aria-labelledby="contact-title">
        <div className="about-contact-info">
          <h2 id="contact-title">Contact us</h2>
          <p>
            Want to join as a supplier or a shop, or have a question about an order? Send us a message and the
            Wasla team will get back to you.
          </p>
        </div>

        <form className="about-form" onSubmit={handleSubmit} noValidate>
          <div className="field">
            <label htmlFor="ct-name">Name</label>
            <input
              id="ct-name"
              type="text"
              autoComplete="name"
              placeholder="Your name"
              className={errors.name ? 'invalid' : ''}
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
            <span className="error">{errors.name}</span>
          </div>
          <div className="field">
            <label htmlFor="ct-email">Email</label>
            <input
              id="ct-email"
              type="email"
              autoComplete="email"
              placeholder="you@example.com"
              className={errors.email ? 'invalid' : ''}
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
            <span className="error">{errors.email}</span>
          </div>
          <div className="field">
            <label htmlFor="ct-message">Message</label>
            <textarea
              id="ct-message"
              rows={4}
              placeholder="How can we help?"
              className={errors.message ? 'invalid' : ''}
              value={message}
              onChange={(e) => setMessage(e.target.value)}
            />
            <span className="error">{errors.message}</span>
          </div>
          <button type="submit" className="btn btn-solid btn-full">Send message</button>
          <p className="auth-note" role="status">{note}</p>
        </form>
      </section>
    </main>
  );
}
