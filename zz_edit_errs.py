import pathlib


def sub(s: str, old: str, new: str) -> str:
    assert s.count(old) == 1, old
    return s.replace(old, new)


NOTE = """  // Separate, because only a failed load is worth a Retry: loading again does
  // not repeat a create.
  const [loadErr, setLoadErr] = useState<string | null>(null);
  const [createErr, setCreateErr] = useState<string | null>(null);
"""
SHARED = "      // The load and the create share one alert, so each says which it was.\n"
ALERTS = """      {/* Live regions: text that appears on its own is silent to a screen
          reader, so a failed load or create would go unnoticed. */}
      {createErr && <p><span className="pill red" role="alert">{createErr}</span></p>}
      {loadErr && (
        <p>
          <span className="pill red" role="alert">{loadErr}</span>{' '}
          <button onClick={retry}>Retry</button>
        </p>
      )}
"""


def common(path: str) -> str:
    s = pathlib.Path(path).read_text()
    s = sub(s, "  const [err, setErr] = useState<string | null>(null);\n", NOTE)
    s = sub(s, SHARED + "      setErr(`Could not load", "      setLoadErr(`Could not load")
    s = sub(s, "    setCreating(true);\n", "    setCreating(true);\n    setCreateErr(null);\n")
    s = sub(s, "setErr(`Could not create", "setCreateErr(`Could not create")
    start = s.index("      {err && (\n")
    closing = "        </p>\n      )}\n"
    end = s.index(closing, start) + len(closing)
    return s[:start] + ALERTS + s[end:]


PAGES = "web/src/pages/"
s = common(PAGES + "TwinsPage.tsx")
s = sub(s, "      setErr(null);\n", "      setLoadErr(null);\n")
s = sub(s, "  useEffect(() => { void load(); }, []);\n", """  useEffect(() => { void load(); }, []);

  // Clears the alert first, so a second failure does not look like the click
  // did nothing.
  const retry = () => {
    setLoadErr(null);
    void load();
  };
""")
pathlib.Path(PAGES + "TwinsPage.tsx").write_text(s)

s = common(PAGES + "ObjectivesPage.tsx")
s = sub(s, "      setErr(null);\n      setLoaded(true);", "      setLoadErr(null);\n      setLoaded(true);")
s = sub(s, "    setErr(null);\n    void load();", "    setLoadErr(null);\n    void load();")
s = sub(s, "{!loaded && !err && (", "{!loaded && !loadErr && (")
s = sub(s, """  // Whether the list has been read at least once. `err` alone cannot say:
  // a failed create sets it too, and the list is still known then.
""", """  // Whether the list has been read at least once. `loadErr` alone cannot say:
  // a reload can fail after a read that worked.
""")
pathlib.Path(PAGES + "ObjectivesPage.tsx").write_text(s)

TEST = """import { fireEvent, render, screen, waitFor } from '@testing-library/react';
@ROUTER_IMPORT@import { beforeEach, describe, expect, it, vi } from 'vitest';

// vi.mock is hoisted above the imports, so the stubs have to be created inside
// the factory and reached through vi.hoisted rather than closed over.
const { get, post } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post, put: vi.fn(), del: vi.fn() } };
});

import { APIError } from '@/api/client';
import { @PAGE@ } from './@PAGE@';

describe('@PAGE@ reload failure', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup.
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
  });

  const submit = async () => {
    get.mockResolvedValue([]);
    render(@ELEMENT@);
    await screen.findByText(/@EMPTY@/);
    fireEvent.change(screen.getByRole('textbox', { name: '@FIELD@' }), { target: { value: 'Platform' } });
    fireEvent.click(screen.getByRole('button', { name: 'Create' }));
  };

  it('offers Retry when the reload after a create fails', async () => {
    // The create itself works; everything read after it is refused.
    post.mockImplementation(() => {
      get.mockRejectedValue(new APIError(503, '{"message":"database unavailable"}'));
      return Promise.resolve({});
    });
    await submit();

    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent('Could not load @LIST@: database unavailable'),
    );
    get.mockResolvedValue([]);
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));

    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument());
    expect(post).toHaveBeenCalledTimes(1);
  });

  it('offers no Retry when the create itself fails', async () => {
    post.mockRejectedValue(new APIError(400, '{"message":"refused"}'));
    await submit();

    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent('Could not create @NOUN@ “Platform”: refused'),
    );
    expect(screen.queryByRole('button', { name: 'Retry' })).not.toBeInTheDocument();
  });
});
"""
VALUES = [
    {"PAGE": "TwinsPage", "ROUTER_IMPORT": "import { MemoryRouter } from 'react-router-dom';\n",
     "ELEMENT": "<MemoryRouter><TwinsPage /></MemoryRouter>", "EMPTY": "No twins yet",
     "FIELD": "Name", "LIST": "twins", "NOUN": "twin"},
    {"PAGE": "ObjectivesPage", "ROUTER_IMPORT": "", "ELEMENT": "<ObjectivesPage />",
     "EMPTY": "No objectives yet", "FIELD": "Title", "LIST": "objectives", "NOUN": "objective"},
]
for values in VALUES:
    text = TEST
    for key, value in values.items():
        text = text.replace(f"@{key}@", value)
    pathlib.Path(f"{PAGES}{values['PAGE']}.reload-failure.test.tsx").write_text(text)
