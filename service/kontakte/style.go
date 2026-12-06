package kontakte

import "github.com/teapotovh/teapot/lib/ui"

var HeaderStyle = ui.MustParseStyle(`
	margin: var(--size-3) 0;
`)

var TableStyle = ui.MustParseStyle(`
	width: 100%;
	margin: var(--size-2) 0;
	border-collapse: collapse;
	border-top: var(--theme-border-width) solid var(--theme-border-0);
`)

var TableHeadCellStyle = ui.MustParseStyle(`
	padding: var(--size-2) var(--size-3);
	color: var(--theme-muted-0);
	font-size: var(--font-size-0);
	font-weight: var(--font-weight-5);
	text-align: left;
	border-bottom: var(--theme-border-width) solid var(--theme-border-0);
`)

var TableRowStyle = ui.MustParseStyle(`
	&:nth-child(even) {
		background: var(--theme-background-2);
	}

	&:hover {
		background: var(--theme-background-3);
	}
`)

var TableCellStyle = ui.MustParseStyle(`
	padding: var(--size-3);
	vertical-align: middle;
	text-align: left;
	border-bottom: var(--theme-border-width) solid var(--theme-border-0);
`)

var TableCellActionsStyle = ui.MustParseStyle(`
	text-align: right;
`)

var TableUserStyle = ui.MustParseStyle(`
	display: flex;
	align-items: center;
	gap: var(--size-2);
`)

var TableCellDNStyle = ui.MustParseStyle(`
	display: none;

	@media (min-width: 768px) {
		& {
			display: table-cell;
		}
	}
`)

var TableEmptyStyle = ui.MustParseStyle(`
	color: var(--theme-muted-0);
	text-align: center;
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
