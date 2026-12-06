package kontakte

import "github.com/teapotovh/teapot/lib/ui"

var HeaderStyle = ui.MustParseStyle(`
	margin: var(--size-3) 0;
`)

var FormStyle = ui.MustParseStyle(`
	display: grid;
	grid-template-columns: repeat(auto-fit, minmax(16rem, 1fr));
	gap: var(--size-3) var(--size-2);

	& .error {
		grid-column: 1 / -1;
	}
`)

var FormButtonGroupStyle = ui.MustParseStyle(`
	grid-column: 1 / -1;
	display: flex;
	flex-direction: row;
	flex-wrap: wrap;
	justify-content: flex-end;
	gap: var(--size-2);
`)
