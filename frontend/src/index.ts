import {
  div,
  table,
  tr,
  td,
  th,
  thead,
  tbody,
  ul,
  li,
  button,
  dialog,
  form,
  label,
  input,
  br,
} from "./lib/html.js";

type Thing = {
  ID: number;
  CreatorID: number;
  Address: string;
  Type: string;
  Created: string;
  Description: string;
  Reason: string;
  Remove: string;
  License: string;
  Version: string;
  Name: string;
  URL: string;
  DownloadMethod: string;
  RequestSource: string;
  CreationDate: string | null;
  Subscribed: boolean;
  Owner: boolean;
  CreatorName: string;
};
const stringSort = new Intl.Collator().compare;

const username = await fetch("/rest/v1/auth/username").then((resp) =>
  resp.json(),
);

class DataController {
  #fns: ((data: Thing[]) => void)[] = [];
  #data: Thing[] = [];

  constructor() {
    fetch("/rest/v1/auth/things", { headers: { Accept: "application/json" } })
      .then((resp) => resp.json())
      .then((data: Thing[]) => {
        this.#data = Array.from(
          new Map(
            [...data, ...this.#data].map((thing) => [thing.ID, thing]),
          ).values(),
        );
        this.update();
      });
    const source = new EventSource("/things/listen");
    source.addEventListener("thingsSSE", (event) => {
      // console.log(event.data);
      console.log(JSON.parse(event.data));
      const newThing: Thing = JSON.parse(event.data);
      this.#data.push(newThing);
      this.update();
    });
  }

  register(fn: (data: Thing[]) => void) {
    this.#fns.push(fn);
  }

  add(thing: Thing) {}

  update() {
    for (const thing of this.#data) {
      thing.Owner = thing.CreatorName === username;
      thing.Subscribed = thing.CreatorName === username || thing.Subscribed;
    }

    for (const fn of this.#fns) {
      fn(this.#data);
    }
  }
}

const dataController = new DataController();
const formatDate = (iso?: string | null): string => {
  if (!iso) return "";
  const d = new Date(iso);
  if (isNaN(d.getTime())) return iso;
  return d.toLocaleDateString("en-GB", {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
  });
};

const createTable = (
  type: string,
  columns: Record<string, keyof Thing> = {},
) => {
  const body = tbody();

  let data: Thing[] = [];
  let sort: "" | keyof Thing = "",
    sortDir = 0,
    onlySubscribed = false;
  const update = () => {
    body.replaceChildren(
      ...data
        .filter(
          (row) => row.Type === type && (!onlySubscribed || row.Subscribed),
        )
        .toSorted((a: Thing, b: Thing) => {
          if (sort === "") {
            return 0;
          }
          let value = stringSort(a[sort] as string, b[sort] as string);
          return value * sortDir;
        })
        .map((row) =>
          tr([
            td(row.Name),
            td(row.Address),
            td(row.Reason),
            td(row.Description),
            td(row.RequestSource),
            td(formatDate(row.CreationDate) ?? ""),
            td(formatDate(row.Remove)),
            Object.values(columns).map((col) => td(row[col] + "")),
            td(
              row.Owner
                ? "Owner"
                : button(
                    {
                      click: function (this: HTMLButtonElement) {
                        fetch("/rest/v1/auth/subscriber", {
                          method: row.Subscribed ? "delete" : "post",
                          headers: { "Content-Type": "application/json" },
                          body: JSON.stringify({
                            Username: "",
                            ThingID: row.ID,
                          }),
                        }).then((resp) => {
                          if (resp.status >= 400) {
                            return resp.text().then(alert);
                          }

                          row.Subscribed = !row.Subscribed;
                          this.innerText = row.Subscribed
                            ? "Unsubscribe"
                            : "Subscribe";
                          update();
                        });
                      },
                    },
                    row.Subscribed ? "Unsubscribe" : "Subscribe",
                  ),
            ),
          ]),
        ),
    );
  };

  dataController.register((d: Thing[]) => {
    data = d;
    update();
  });
  const entryBox = function (
    id: string,
    l: string,
    placeholder = l,
    type = "text",
  ) {
    return [
      label({ for: id }, l),
      input({ type, id: id, name: id, placeholder: placeholder }),
      br(),
    ];
  };

  let current: HTMLLIElement;
  const selectFilterDir = (
    self: HTMLLIElement,
    sortdir: number,
    id: keyof Thing,
  ) => {
    sortDir = sortdir;
    sort = id;
    update();
    current?.classList.remove("selected");
    current = self;
    self.classList.add("selected");
  };

  const headerTags = function (id: keyof Thing, columnName: string) {
    return [
      th([
        columnName,
        button(
          {
            click: function (this: HTMLLIElement) {
              selectFilterDir(this, 1, id);
            },

            class: "arrow up",
          },
          "",
        ),
        button(
          {
            click: function (this: HTMLLIElement) {
              selectFilterDir(this, -1, id);
            },
            class: "arrow down",
          },
          "",
        ),
      ]),
    ];
  };
  return [
    button(
      {
        click: () => {
          const d = dialog({}, [
            form(
              {
                submit: function (this: HTMLFormElement, e: Event) {
                  e.preventDefault();

                  if (!this.checkValidity()) {
                    return;
                  }

                  const data = Object.fromEntries(new FormData(this).entries());

                  if (!data["Remove"]) {
                    delete data["Remove"];
                  } else {
                    data["Remove"] = new Date(
                      String(data["Remove"]),
                    ).toISOString();
                  }

                  if (!data["CreationDate"]) {
                    delete data["CreationDate"];
                  } else {
                    data["CreationDate"] = new Date(
                      String(data["CreationDate"]),
                    ).toISOString();
                  }

                  fetch("/rest/v1/auth/things", {
                    method: "post",
                    headers: { "Content-Type": "application/json" },
                    body: JSON.stringify(data),
                  }).then((resp) => {
                    if (resp.status >= 400) {
                      return resp.text().then(alert);
                    }

                    d.close();
                    d.remove();
                  });
                },
                reset: function (this: HTMLFormElement) {
                  d.close();
                  d.remove();
                },
              },
              [
                input({ type: "hidden", name: "Type", value: type }),
                entryBox("Name", "Name", "Name of " + type),
                entryBox("Address", "Address", "Location of " + type),
                entryBox("Reason", "Reason", "Reason for " + type),
                entryBox(
                  "Description",
                  "Description",
                  "Description of " + type,
                ),
                entryBox(
                  "RequestSource",
                  "Request Source",
                  "eg: Jira ticket link",
                ),
                entryBox("CreationDate", "Creation Date", "", "date"),
                entryBox("Remove", "Remove", "", "date"),
                Object.entries(columns).map(([label, id]) =>
                  entryBox(id, label),
                ),
                button({ type: "submit" }, "Add"),
                button({ type: "reset" }, "Cancel"),
              ],
            ),
          ]);

          document.body.append(d);

          d.showModal();
        },
      },
      "New",
    ),
    button(
      {
        click: function (this: HTMLButtonElement) {
          onlySubscribed = !onlySubscribed;
          this.innerText = onlySubscribed ? "Show all" : "Show Only Subscribed";
          update();
        },
      },
      "Show Only subscribed",
    ),
    table([
      thead(
        tr([
          headerTags("Name", "Name"),
          headerTags("Address", "Address"),
          headerTags("Reason", "Reason"),
          headerTags("Description", "Description"),
          headerTags("RequestSource", "Request Source"),
          headerTags("CreationDate", "Creation Date"),
          headerTags("Remove", "Remove"),
          Object.entries(columns).map(([label, id]) => headerTags(id, label)),
        ]),
        th("Subscribed"),
      ),
      body,
    ]),
  ];
};

const selectTypeFilter = (self: HTMLLIElement, children: Node[]) => {
  for (const tf of typeFilters) {
    tf.classList.remove("selected");
  }
  self.classList.add("selected");

  wrapper.replaceChildren(...children);
};

const wrapper = div(),
  s3table = createTable("s3"),
  filetable = createTable("file", { License: "License" }),
  dirtable = createTable("dir", { License: "License" }),
  resourcetable = createTable("resource", {
    License: "License",
    "Download Method": "DownloadMethod",
    URL: "URL",
  }),
  openstacktable = createTable("openstack"),
  irodstable = createTable("irods"),
  typeFilters = [
    li(
      {
        click: function (this: HTMLLIElement) {
          selectTypeFilter(this, s3table);
        },
      },
      "s3",
    ),
    li(
      {
        click: function (this: HTMLLIElement) {
          selectTypeFilter(this, filetable);
        },
      },
      "file",
    ),
    li(
      {
        click: function (this: HTMLLIElement) {
          selectTypeFilter(this, dirtable);
        },
      },
      "dir",
    ),
    li(
      {
        click: function (this: HTMLLIElement) {
          selectTypeFilter(this, resourcetable);
        },
      },
      "resource",
    ),
    li(
      {
        click: function (this: HTMLLIElement) {
          selectTypeFilter(this, openstacktable);
        },
      },
      "openstack",
    ),
    li(
      {
        click: function (this: HTMLLIElement) {
          selectTypeFilter(this, irodstable);
        },
      },
      "irods",
    ),
  ];

document.body.replaceChildren(ul(typeFilters), wrapper);
