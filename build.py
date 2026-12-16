"""Rebuild the portable CLI from ordered Python source sections."""
from pathlib import Path

ROOT = Path(__file__).resolve().parent
PARTS = ('common', 'state', 'catalogs', 'sources', 'pip_package', 'removal', 'cli')


def render():
    sections = []
    for part in PARTS:
        lines = (ROOT / 'src' / (part + '.py')).read_text().splitlines()
        sections.append('\n'.join(line for line in lines if not line.startswith('from .')).strip())
    return '\n\n\n'.join(sections) + '\n'


if __name__ == '__main__':
    script = render()
    compile(script, 'toolbox', 'exec')
    target = ROOT / 'toolbox'
    target.write_text(script)
    target.chmod(0o755)
